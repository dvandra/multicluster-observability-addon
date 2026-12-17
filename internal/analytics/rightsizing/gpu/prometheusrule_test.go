package gpu

import (
	"testing"

	"github.com/stolostron/multicluster-observability-addon/internal/analytics/rightsizing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGeneratePrometheusRuleUsesProfilesAndInterval(t *testing.T) {
	config := rightsizing.RSConfigMapData{
		PrometheusRuleConfig: rightsizing.GetDefaultWorkloadPrometheusRuleConfig(),
	}
	config.PrometheusRuleConfig.EvaluationInterval = "30m"
	config.PrometheusRuleConfig.RecommendationPercentage = 120

	rule, err := GeneratePrometheusRule(config)
	require.NoError(t, err)
	assert.Equal(t, rightsizing.GPUPrometheusRuleName, rule.Name)
	require.Len(t, rule.Spec.Groups, 8)
	assert.Equal(t, "30m", string(*rule.Spec.Groups[0].Interval))
	assert.Equal(t, rightsizing.DefaultEvaluationInterval1d, string(*rule.Spec.Groups[3].Interval))

	var records string
	profiles := map[string]bool{}
	for _, group := range rule.Spec.Groups {
		for _, r := range group.Rules {
			records += r.Record + " " + r.Expr.String() + "\n"
			if r.Labels != nil {
				profiles[r.Labels["profile"]] = true
			}
		}
	}
	assert.Contains(t, records, "acm_rs:gpu:pod_workload:relabel:5m")
	assert.Contains(t, records, `nvidia.com/gpu|amd.com/gpu`)
	assert.Contains(t, records, "[30m:]")
	assert.Contains(t, records, "quantile_over_time(0.99,")
	assert.Contains(t, records, "quantile_over_time(0.95,")
	assert.Contains(t, records, "acm_rs:namespace:gpu_recommendation")
	assert.Contains(t, records, "(120/100)")
	assert.Contains(t, records, "phase=\"Running\"")
	assert.Contains(t, records, "modelName")
	assert.Contains(t, records, "kubevirt_vm_resource_requests")
	assert.Contains(t, records, "label_vm_kubevirt_io_name")
	assert.Contains(t, records, "acm_rs:vm:gpu_usage")
	assert.Contains(t, records, "acm_rs:vm:gpu_request")
	assert.True(t, profiles["Max OverAll"])
	assert.True(t, profiles["P99"])
	assert.True(t, profiles["P95"])
}
