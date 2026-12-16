// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"encoding/json"
	"testing"

	"github.com/perses/perses/go-sdk/dashboard"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestForecastDashboards verifies the cluster, namespace, VM, and GPU forecast dashboards.
func TestForecastDashboards(t *testing.T) {
	for _, tc := range []struct {
		name    string
		build   func(string, string, string) (dashboard.Builder, error)
		id      string
		title   string
		vars    []string
		metrics []string
	}{
		{
			name:    "cluster",
			build:   BuildClusterForecast,
			id:      "acm-rs-cluster-forecast",
			title:   "ACM Right-Sizing Cluster Forecast",
			vars:    []string{"cluster", "history"},
			metrics: []string{"acm_rs:cluster:cpu_usage", "acm_rs:cluster:memory_usage"},
		},
		{
			name:    "namespace",
			build:   BuildNamespaceForecast,
			id:      "acm-rs-namespace-forecast",
			title:   "ACM Right-Sizing Namespace Forecast",
			vars:    []string{"cluster", "history", "namespace"},
			metrics: []string{"acm_rs:namespace:cpu_usage", "acm_rs:namespace:memory_usage"},
		},
		{
			name:    "vm",
			build:   BuildVMForecast,
			id:      "acm-rs-vm-forecast",
			title:   "ACM Right-Sizing VM Forecast",
			vars:    []string{"cluster", "history", "namespace", "vm"},
			metrics: []string{"acm_rs_vm:namespace:cpu_usage", "acm_rs_vm:namespace:memory_usage"},
		},
		{
			name:    "gpu",
			build:   BuildGPUForecast,
			id:      "acm-rs-gpu-forecast",
			title:   "ACM Right-Sizing GPU Forecast",
			vars:    []string{"cluster", "history", "namespace"},
			metrics: []string{"acm_rs:namespace:gpu_request", "acm_rs:namespace:gpu_usage"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := tc.build(testProject, testDatasource, testClusterLbl)
			require.NoError(t, err)
			assert.Equal(t, tc.id, db.Dashboard.Metadata.Name)
			assert.Equal(t, tc.title, db.Dashboard.Spec.Display.Name)

			names := extractVarNames(db.Dashboard.Spec.Variables)
			for _, v := range tc.vars {
				assert.Contains(t, names, v)
			}

			raw, err := json.Marshal(db.Dashboard.Spec)
			require.NoError(t, err)
			spec := string(raw)
			assert.Contains(t, spec, testDatasource)
			assert.Contains(t, spec, `profile=\"P95\"`)
			assert.Contains(t, spec, `profile=\"Max OverAll\"`)
			assert.Contains(t, spec, "offset 7d")
			assert.Contains(t, spec, "offset 28d")
			assert.NotContains(t, spec, ") offset")
			assert.Contains(t, spec, `"instant":true`)
			assert.Contains(t, spec, "$history")
			assert.Contains(t, spec, "1.10")
			assert.Contains(t, spec, "1.25")
			assert.Contains(t, spec, "dashed")
			assert.Contains(t, spec, `"width":18`)
			for _, metric := range tc.metrics {
				assert.Contains(t, spec, "sum("+metric+"{")
			}
			if tc.name != "cluster" {
				assert.Contains(t, spec, "sum by (")
			}
		})
	}
}
