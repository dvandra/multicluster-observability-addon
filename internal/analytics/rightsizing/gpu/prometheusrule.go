package gpu

import (
	"fmt"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stolostron/multicluster-observability-addon/internal/analytics/rightsizing"
	rsworkload "github.com/stolostron/multicluster-observability-addon/internal/analytics/rightsizing/workload"
)

const gpuMappingMetric = "acm_rs:gpu:pod_workload:relabel:5m"

// gpuDeviceResource matches NVIDIA and AMD device requests.
const gpuDeviceResource = `resource=~"nvidia.com/gpu|amd.com/gpu"`

// aggregatedGPUMetrics are the rolling series rolled up over 1d for every profile.
// gpu_type is included so the dashboard can show which device resource was requested.
var aggregatedGPUMetrics = []string{
	"gpu_request",
	"gpu_usage",
	"gpu_memory_used",
	"gpu_memory_total",
	"gpu_power_usage_watts",
	"gpu_temperature_celsius",
	"gpu_sm_clock_hertz",
	"gpu_memory_clock_hertz",
	"gpu_type",
	// Per-model series. gpu_model is the summed utilization; gpu_model_util is the average.
	"gpu_model",
	"gpu_model_util",
}

// GeneratePrometheusRule builds the GPU right-sizing PrometheusRule.
// Daily rules use the cpuAggregator profile list: the GPU dashboard has one
// profile selector, and these series are device utilization rather than the
// CPU/memory split used by the other right-sizing features.
func GeneratePrometheusRule(configData rightsizing.RSConfigMapData) (monitoringv1.PrometheusRule, error) {
	nsFilter, err := rightsizing.BuildNamespaceFilter(configData.PrometheusRuleConfig)
	if err != nil {
		return monitoringv1.PrometheusRule{}, err
	}
	labelJoin, err := rightsizing.BuildLabelJoin(configData.PrometheusRuleConfig.LabelFilterCriteria)
	if err != nil {
		return monitoringv1.PrometheusRule{}, err
	}

	rb := rightsizing.NewRuleBuilder(labelJoin)
	evalInterval := rightsizing.ResolveEvaluationInterval(configData.PrometheusRuleConfig)
	eval1dInterval := rightsizing.ResolveEvaluationInterval1d(configData.PrometheusRuleConfig)
	interval := string(evalInterval)

	return monitoringv1.PrometheusRule{
		Name:       rightsizing.GPUPrometheusRuleName,
		Namespace:  rightsizing.MonitoringNamespace,
		Kind:       "PrometheusRule",
		APIVersion: "monitoring.coreos.com/v1",
		Spec: monitoringv1.PrometheusRuleSpec{
			Groups: []monitoringv1.RuleGroup{
				{Name: "acm-right-sizing-gpu-namespace-5m.rules", Interval: &evalInterval, Rules: buildNamespaceRolling(nsFilter, rb, interval)},
				{Name: "acm-right-sizing-gpu-workload-5m.rules", Interval: &evalInterval, Rules: buildWorkloadPodRolling(nsFilter, rb, interval)},
				{Name: "acm-right-sizing-gpu-cluster-5m.rules", Interval: &evalInterval, Rules: buildClusterRolling(nsFilter, rb, interval)},
				{Name: "acm-right-sizing-gpu-namespace-1d.rules", Interval: &eval1dInterval, Rules: buildDaily(configData, rb, "namespace")},
				{Name: "acm-right-sizing-gpu-workload-1d.rules", Interval: &eval1dInterval, Rules: append(buildDaily(configData, rb, "pod"), buildDaily(configData, rb, "workload")...)},
				{Name: "acm-right-sizing-gpu-cluster-1d.rules", Interval: &eval1dInterval, Rules: buildDaily(configData, rb, "cluster")},
				{Name: "acm-right-sizing-gpu-vm-5m.rules", Interval: &evalInterval, Rules: buildVMRolling(nsFilter, rb, interval)},
				{Name: "acm-right-sizing-gpu-vm-1d.rules", Interval: &eval1dInterval, Rules: buildVMDaily(configData, rb)},
			},
		},
	}, nil
}

func buildNamespaceRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	return []monitoringv1.Rule{
		rb.Rule("acm_rs:namespace:gpu_request:5m", sumRolling(
			fmt.Sprintf(`kube_pod_container_resource_requests{%s, %s, container!=""}`, nsFilter, gpuDeviceResource),
			"namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_usage:5m", sumRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_memory_used:5m", sumRolling(
			fmt.Sprintf(`accelerator_memory_used_bytes{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_memory_total:5m", sumRolling(
			fmt.Sprintf(`(DCGM_FI_DEV_FB_USED{%s} + DCGM_FI_DEV_FB_FREE{%s})`, nsFilter, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_power_usage_watts:5m", sumRolling(
			fmt.Sprintf(`accelerator_power_usage_watts{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_temperature_celsius:5m", maxRolling(
			fmt.Sprintf(`accelerator_temperature_celsius{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_sm_clock_hertz:5m", maxRolling(
			fmt.Sprintf(`accelerator_sm_clock_hertz{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_memory_clock_hertz:5m", maxRolling(
			fmt.Sprintf(`accelerator_memory_clock_hertz{%s}`, nsFilter), "namespace", interval)),
		rb.Rule("acm_rs:namespace:gpu_type:5m", fmt.Sprintf(
			`max by (namespace, resource) (kube_pod_container_resource_requests{%s, %s, container!=""})`, nsFilter, gpuDeviceResource)),
		rb.Rule("acm_rs:namespace:gpu_model:5m", sumRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "namespace, modelName", interval)),
		rb.Rule("acm_rs:namespace:gpu_model_util:5m", avgRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "namespace, modelName", interval)),
	}
}

func buildWorkloadPodRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	rules := []monitoringv1.Rule{
		rb.Rule(gpuMappingMetric, rsworkload.PodWorkloadRelabelExpr(nsFilter)),
	}
	for _, level := range []struct {
		name, by string
	}{
		{"pod", "namespace, pod, workload, workload_type"},
		{"workload", "namespace, workload, workload_type"},
	} {
		rules = append(rules,
			rb.Rule("acm_rs:"+level.name+":gpu_request:5m", joinedRolling(
				fmt.Sprintf(`kube_pod_container_resource_requests{%s, %s, container!=""}`, nsFilter, gpuDeviceResource),
				level.by, interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_usage:5m", joinedRolling(
				fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), level.by, interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_memory_used:5m", joinedRolling(
				fmt.Sprintf(`accelerator_memory_used_bytes{%s}`, nsFilter), level.by, interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_memory_total:5m", joinedRolling(
				fmt.Sprintf(`(DCGM_FI_DEV_FB_USED{%s} + DCGM_FI_DEV_FB_FREE{%s})`, nsFilter, nsFilter), level.by, interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_power_usage_watts:5m", joinedRolling(
				fmt.Sprintf(`accelerator_power_usage_watts{%s}`, nsFilter), level.by, interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_temperature_celsius:5m", joinedRolling(
				fmt.Sprintf(`accelerator_temperature_celsius{%s}`, nsFilter), level.by, interval, false)),
			rb.Rule("acm_rs:"+level.name+":gpu_sm_clock_hertz:5m", joinedRolling(
				fmt.Sprintf(`accelerator_sm_clock_hertz{%s}`, nsFilter), level.by, interval, false)),
			rb.Rule("acm_rs:"+level.name+":gpu_memory_clock_hertz:5m", joinedRolling(
				fmt.Sprintf(`accelerator_memory_clock_hertz{%s}`, nsFilter), level.by, interval, false)),
			rb.Rule("acm_rs:"+level.name+":gpu_type:5m", joinedRolling(
				fmt.Sprintf(`kube_pod_container_resource_requests{%s, %s, container!=""}`, nsFilter, gpuDeviceResource),
				level.by+", resource", interval, false)),
			rb.Rule("acm_rs:"+level.name+":gpu_model:5m", joinedRolling(
				fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), level.by+", modelName", interval, true)),
			rb.Rule("acm_rs:"+level.name+":gpu_model_util:5m", joinedAvg(
				fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), level.by+", modelName", interval)),
		)
	}
	return rules
}

func buildClusterRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	return []monitoringv1.Rule{
		rb.RuleNoJoin("acm_rs:cluster:gpu_request:5m", sumRolling(
			fmt.Sprintf(`kube_pod_container_resource_requests{%s, %s, container!=""}`, nsFilter, gpuDeviceResource), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_usage:5m", sumRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_memory_used:5m", sumRolling(
			fmt.Sprintf(`accelerator_memory_used_bytes{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_memory_total:5m", sumRolling(
			fmt.Sprintf(`(DCGM_FI_DEV_FB_USED{%s} + DCGM_FI_DEV_FB_FREE{%s})`, nsFilter, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_power_usage_watts:5m", sumRolling(
			fmt.Sprintf(`accelerator_power_usage_watts{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_temperature_celsius:5m", maxRolling(
			fmt.Sprintf(`accelerator_temperature_celsius{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_sm_clock_hertz:5m", maxRolling(
			fmt.Sprintf(`accelerator_sm_clock_hertz{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_memory_clock_hertz:5m", maxRolling(
			fmt.Sprintf(`accelerator_memory_clock_hertz{%s}`, nsFilter), "cluster", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_model:5m", sumRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "cluster, modelName", interval)),
		rb.RuleNoJoin("acm_rs:cluster:gpu_model_util:5m", avgRolling(
			fmt.Sprintf(`accelerator_gpu_utilization{%s}`, nsFilter), "cluster, modelName", interval)),
	}
}

// buildVMRolling records GPU request, usage, power, and model for KubeVirt virtual machines.
// virt-launcher pods carry vm.kubevirt.io/name, which is how DCGM series are attributed to a VM.
func buildVMRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	return []monitoringv1.Rule{
		rb.Rule("acm_rs:vm:gpu_request:5m", sumRolling(vmGPURequest(nsFilter), "namespace, vm", interval)),
		rb.Rule("acm_rs:vm:gpu_usage:5m", sumRolling(vmDCGM(nsFilter, "accelerator_gpu_utilization", "namespace, vm"), "namespace, vm", interval)),
		rb.Rule("acm_rs:vm:gpu_power_usage_watts:5m", sumRolling(vmDCGM(nsFilter, "accelerator_power_usage_watts", "namespace, vm"), "namespace, vm", interval)),
		rb.Rule("acm_rs:vm:gpu_memory_used:5m", sumRolling(vmDCGM(nsFilter, "accelerator_memory_used_bytes", "namespace, vm"), "namespace, vm", interval)),
		rb.Rule("acm_rs:vm:gpu_type:5m", fmt.Sprintf(`max by (namespace, vm, resource) (%s)`, vmGPURequest(nsFilter))),
		rb.Rule("acm_rs:vm:gpu_model:5m", sumRolling(vmDCGM(nsFilter, "accelerator_gpu_utilization", "namespace, vm, modelName"), "namespace, vm, modelName", interval)),
		rb.Rule("acm_rs:vm:gpu_model_util:5m", fmt.Sprintf(
			`max_over_time(%s[%s:])`, vmDCGMAvg(nsFilter, "accelerator_gpu_utilization", "namespace, vm, modelName"), interval)),
	}
}

func buildVMDaily(configData rightsizing.RSConfigMapData, rb *rightsizing.RuleBuilder) []monitoringv1.Rule {
	return buildDailyMetrics(configData, rb, "vm", []string{
		"gpu_request", "gpu_usage", "gpu_power_usage_watts", "gpu_memory_used", "gpu_type", "gpu_model", "gpu_model_util",
	})
}

// vmGPURequest is the GPU device count for a virtual machine.
// The virt-launcher pod request is preferred, because KubeVirt host-device GPUs
// are allocated on that pod and are not always present on kubevirt_vm_resource_requests.
// The VM spec metric fills in when the launcher series is absent. or keeps the pod
// count when both exist for the same VM and resource, so the two sources are not added.
func vmGPURequest(nsFilter string) string {
	return fmt.Sprintf(
		`(sum by (namespace, vm, resource) (
		    kube_pod_container_resource_requests{%[1]s, %[2]s, container!=""}
		    * on (namespace, pod) group_left(vm) %[3]s
		  ))
		  or
		  (sum by (namespace, vm, resource) (
		    label_replace(kubevirt_vm_resource_requests{%[1]s, %[2]s}, "vm", "$1", "name", "(.*)")
		  ))`,
		nsFilter, gpuDeviceResource, vmPodMapping(nsFilter))
}

// vmDCGM attaches DCGM series to the VM that owns the virt-launcher pod.
func vmDCGM(nsFilter, metric, by string) string {
	return fmt.Sprintf(
		`sum by (%s) (%s{%s} * on (namespace, pod) group_left(vm) %s)`,
		by, metric, nsFilter, vmPodMapping(nsFilter))
}

func vmDCGMAvg(nsFilter, metric, by string) string {
	return fmt.Sprintf(
		`avg by (%s) (%s{%s} * on (namespace, pod) group_left(vm) %s)`,
		by, metric, nsFilter, vmPodMapping(nsFilter))
}

func vmPodMapping(nsFilter string) string {
	return fmt.Sprintf(
		`max by (namespace, pod, vm) (label_replace(kube_pod_labels{%s, label_vm_kubevirt_io_name!=""}, "vm", "$1", "label_vm_kubevirt_io_name", "(.*)"))`,
		nsFilter)
}

func buildDaily(configData rightsizing.RSConfigMapData, rb *rightsizing.RuleBuilder, level string) []monitoringv1.Rule {
	return buildDailyMetrics(configData, rb, level, aggregatedGPUMetrics)
}

func buildDailyMetrics(configData rightsizing.RSConfigMapData, rb *rightsizing.RuleBuilder, level string, metrics []string) []monitoringv1.Rule {
	rp := configData.PrometheusRuleConfig.RecommendationPercentage
	if rp == 0 {
		rp = rightsizing.DefaultRecommendationPercentage
	}
	var rules []monitoringv1.Rule
	for _, profile := range rightsizing.ResolveCpuProfiles(configData.PrometheusRuleConfig) {
		prb := rb.WithProfile(profile.Name)
		for _, metric := range metrics {
			rules = append(rules, prb.RuleWithLabels(
				"acm_rs:"+level+":"+metric,
				profile.AggExpr("acm_rs:"+level+":"+metric+":5m"),
			))
		}
		rules = append(rules,
			prb.RuleWithLabels("acm_rs:"+level+":gpu_recommendation",
				rightsizing.BuildProfiledRecommendationExpr("acm_rs:"+level+":gpu_usage:5m", rp, profile)),
			prb.RuleWithLabels("acm_rs:"+level+":gpu_memory_recommendation",
				rightsizing.BuildProfiledRecommendationExpr("acm_rs:"+level+":gpu_memory_used:5m", rp, profile)),
		)
	}
	return rules
}

func sumRolling(selector, by, interval string) string {
	return fmt.Sprintf(`max_over_time(sum by (%s) (%s)[%s:])`, by, selector, interval)
}

func maxRolling(selector, by, interval string) string {
	return fmt.Sprintf(`max_over_time(max by (%s) (%s)[%s:])`, by, selector, interval)
}

func avgRolling(selector, by, interval string) string {
	return fmt.Sprintf(`max_over_time(avg by (%s) (%s)[%s:])`, by, selector, interval)
}

// joinedAvg is joinedRolling with avg, so per-model utilization stays a 0-100 percent.
func joinedAvg(selector, by, interval string) string {
	return fmt.Sprintf(
		`max_over_time(avg by (%s) (
		  %s
		  * on (namespace, pod) group_left()
		    (max by (namespace, pod) (kube_pod_status_phase{phase="Running"}) == 1)
		  * on (namespace, pod) group_left(workload, workload_type)
		    last_over_time(%s[%s])
		)[%s:])`, by, selector, gpuMappingMetric, interval, interval)
}

// joinedRolling attaches the GPU pod-to-workload mapping and keeps only Running
// pods, matching the workload right-sizing rules. sum controls sum vs max.
func joinedRolling(selector, by, interval string, sum bool) string {
	agg := "max"
	if sum {
		agg = "sum"
	}
	return fmt.Sprintf(
		`max_over_time(%s by (%s) (
		  %s
		  * on (namespace, pod) group_left()
		    (max by (namespace, pod) (kube_pod_status_phase{phase="Running"}) == 1)
		  * on (namespace, pod) group_left(workload, workload_type)
		    last_over_time(%s[%s])
		)[%s:])`, agg, by, selector, gpuMappingMetric, interval, interval)
}
