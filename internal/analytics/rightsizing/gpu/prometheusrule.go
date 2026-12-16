package gpu

import (
	"fmt"

	monitoringv1 "github.com/prometheus-operator/prometheus-operator/pkg/apis/monitoring/v1"
	"github.com/stolostron/multicluster-observability-addon/internal/analytics/rightsizing"
	rsworkload "github.com/stolostron/multicluster-observability-addon/internal/analytics/rightsizing/workload"
)

const gpuMappingMetric = "acm_rs:gpu:pod_workload:relabel:5m"

// gpuDeviceResource matches NVIDIA and AMD extended-resource requests.
const gpuDeviceResource = `resource=~"nvidia.com/gpu|amd.com/gpu"`

// gpuDRADriver matches NVIDIA and AMD Dynamic Resource Allocation drivers.
// Other DRA devices, such as NICs, are not GPUs.
const gpuDRADriver = `driver=~"gpu\\.nvidia\\.com|gpu\\.amd\\.com"`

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
			},
		},
	}, nil
}

// buildNamespaceRolling records 5m namespace GPU series. The request counts DRA devices and extended resources.
func buildNamespaceRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	return []monitoringv1.Rule{
		rb.Rule("acm_rs:namespace:gpu_request:5m", sumRolling(gpuDeviceCount(nsFilter, "namespace"), "namespace", interval)),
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
	}
}

// buildWorkloadPodRolling records 5m pod and workload GPU series, with DRA devices joined to the owning pod.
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
				gpuDeviceCountByPod(nsFilter), level.by, interval, true)),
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
		)
	}
	return rules
}

// buildClusterRolling records 5m cluster GPU series. The request counts DRA devices and extended resources.
func buildClusterRolling(nsFilter string, rb *rightsizing.RuleBuilder, interval string) []monitoringv1.Rule {
	return []monitoringv1.Rule{
		rb.RuleNoJoin("acm_rs:cluster:gpu_request:5m", sumRolling(gpuDeviceCount(nsFilter, "cluster"), "cluster", interval)),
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
	}
}

func buildDaily(configData rightsizing.RSConfigMapData, rb *rightsizing.RuleBuilder, level string) []monitoringv1.Rule {
	rp := configData.PrometheusRuleConfig.RecommendationPercentage
	if rp == 0 {
		rp = rightsizing.DefaultRecommendationPercentage
	}
	var rules []monitoringv1.Rule
	for _, profile := range rightsizing.ResolveCpuProfiles(configData.PrometheusRuleConfig) {
		prb := rb.WithProfile(profile.Name)
		for _, metric := range aggregatedGPUMetrics {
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

// gpuDeviceCount adds DRA-allocated GPU devices to extended-resource GPU requests.
// A side with no series contributes zero, so classic requests still count when DRA is absent.
func gpuDeviceCount(nsFilter, by string) string {
	dra := fmt.Sprintf(`count by (%s) (kube_resourceclaim_status_allocation_device_info{%s,%s})`, by, nsFilter, gpuDRADriver)
	ext := fmt.Sprintf(`sum by (%s) (kube_pod_container_resource_requests{%s,%s,container!=""})`, by, nsFilter, gpuDeviceResource)
	return fmt.Sprintf(`((%s) or ((%s) * 0)) + ((%s) or ((%s) * 0))`, dra, ext, ext, dra)
}

// gpuDeviceCountByPod is gpuDeviceCount labeled by pod, so workload rules can join the pod-to-workload mapping.
// DRA devices are attached with kube_pod_resourceclaim_info.
func gpuDeviceCountByPod(nsFilter string) string {
	dra := fmt.Sprintf(`count by (namespace, pod) (kube_resourceclaim_status_allocation_device_info{%s,%s} * on (namespace, resourceclaim) group_left(pod) (kube_pod_resourceclaim_info{%s}))`, nsFilter, gpuDRADriver, nsFilter)
	ext := fmt.Sprintf(`sum by (namespace, pod) (kube_pod_container_resource_requests{%s,%s,container!=""})`, nsFilter, gpuDeviceResource)
	return fmt.Sprintf(`((%s) or ((%s) * 0)) + ((%s) or ((%s) * 0))`, dra, ext, ext, dra)
}

// sumRolling wraps a selector in a summed rolling window.
func sumRolling(selector, by, interval string) string {
	return fmt.Sprintf(`max_over_time(sum by (%s) (%s)[%s:])`, by, selector, interval)
}

func maxRolling(selector, by, interval string) string {
	return fmt.Sprintf(`max_over_time(max by (%s) (%s)[%s:])`, by, selector, interval)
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
