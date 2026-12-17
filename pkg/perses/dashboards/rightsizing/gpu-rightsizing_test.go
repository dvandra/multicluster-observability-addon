// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildGPUUtilization(t *testing.T) {
	db, err := BuildGPUUtilization(testProject, testDatasource, testClusterLbl)
	require.NoError(t, err)

	spec := db.Dashboard.Spec
	assert.Equal(t, "acm-rs-gpu-utilization", db.Dashboard.Metadata.Name)
	assert.Equal(t, "ACM Right-Sizing GPU", spec.Display.Name)
	require.Len(t, spec.Layouts, 3, "GPU, Workloads, and Virtual Machines sections")

	varNames := extractVarNames(spec.Variables)
	assert.Equal(t, []string{"cluster", "profile", "days", "namespace"}, varNames)

	raw, err := json.Marshal(spec)
	require.NoError(t, err)
	specStr := string(raw)
	assert.Contains(t, specStr, testDatasource)
	assert.Contains(t, specStr, "$profile")
	assert.Contains(t, specStr, "$namespace")
	assert.Contains(t, specStr, "acm_rs:namespace:gpu_recommendation")
	assert.Contains(t, specStr, "acm_rs:namespace:gpu_usage")
	assert.Contains(t, specStr, "acm_rs:namespace:gpu_request")
	assert.Contains(t, specStr, "acm_rs:namespace:gpu_power_usage_watts")
	assert.Contains(t, specStr, "acm_rs:workload:gpu_memory_used")
	assert.Contains(t, specStr, "modelName")
	assert.Contains(t, specStr, "GPU Power (W)")
	assert.Contains(t, specStr, "acm_rs:vm:gpu_request")
	assert.Contains(t, specStr, "acm_rs:vm:gpu_usage")
	assert.Contains(t, specStr, "/ 100")
	assert.Contains(t, specStr, `topk(20, sum by (namespace) (acm_rs:namespace:gpu_usage{`)
	assert.Contains(t, specStr, `topk(20, sum by (namespace, workload, workload_type) (acm_rs:workload:gpu_usage{`)
	assert.Contains(t, specStr, `topk(20, sum by (namespace, vm) (acm_rs:vm:gpu_usage{`)
	assert.NotContains(t, specStr, "topk(20, max_over_time")
	assert.Contains(t, specStr, "[$days:] @ end()")
	assert.Contains(t, specStr, "MergeSeries")
}
