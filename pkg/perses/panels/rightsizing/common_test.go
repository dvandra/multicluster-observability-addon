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

// TestInstantPromQLForcesInstantFlag verifies StatChart queries set instant and omit minStep.
func TestInstantPromQLForcesInstantFlag(t *testing.T) {
	opt := instantPromQL(`max_over_time(up[10d:])`, "PrometheusDemo")
	require.NoError(t, opt.Error)

	raw, err := json.Marshal(opt.Plugin.Spec)
	require.NoError(t, err)

	var spec struct {
		Query   string `json:"query"`
		Instant *bool  `json:"instant,omitempty"`
		MinStep string `json:"minStep"`
	}
	require.NoError(t, json.Unmarshal(raw, &spec))
	assert.Equal(t, `max_over_time(up[10d:])`, spec.Query)
	require.NotNil(t, spec.Instant)
	assert.True(t, *spec.Instant, "Perses 0.55 must run the stat query once via /api/v1/query")
	assert.Empty(t, spec.MinStep, "minStep only applies to query_range")
}
