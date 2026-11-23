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

// TestInstantPromQLForcesInstantFlag verifies StatChart queries request instant mode.
func TestInstantPromQLForcesInstantFlag(t *testing.T) {
	opt := instantPromQL(`max_over_time(up[10d:])`, "PrometheusDemo")
	require.NoError(t, opt.Error)

	raw, err := json.Marshal(opt.Plugin.Spec)
	require.NoError(t, err)

	var spec struct {
		Query   string `json:"query"`
		Instant bool   `json:"instant"`
	}
	require.NoError(t, json.Unmarshal(raw, &spec))
	assert.Equal(t, `max_over_time(up[10d:])`, spec.Query)
	assert.True(t, spec.Instant, "stat queries must set instant:true to avoid query_range fan-out")
}
