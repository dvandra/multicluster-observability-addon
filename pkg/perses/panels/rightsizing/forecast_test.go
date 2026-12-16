// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestWeekdayForecastRequest verifies history-gated same-weekday samples, 10% headroom, and the 25% cap.
func TestWeekdayForecastRequest(t *testing.T) {
	selector := `acm_rs:namespace:cpu_usage{cluster="c",profile="P95"}`
	expr := WeekdayForecastRequest(selector)

	for _, offset := range []string{"7d", "14d", "21d", "28d", "84d"} {
		assert.Contains(t, expr, "offset "+offset)
	}
	assert.Contains(t, expr, "vector($history) >= 7")
	assert.Contains(t, expr, "vector($history) >= 28")
	assert.Contains(t, expr, "vector($history) >= 84")
	assert.Contains(t, expr, "quantile without (ago) (0.5,")
	assert.Contains(t, expr, "clamp_min")
	assert.Contains(t, expr, "* 1.10")
	assert.Contains(t, expr, "* 1.25")
	assert.Contains(t, expr, selector)
	assert.Contains(t, expr, `"ago", "7"`)
	assert.Contains(t, expr, `"ago", "84"`)
	assert.Contains(t, expr, `profile", ".*"`)
}

// TestOffsetSelectorParsesSums verifies offset sits on the vector selector inside a sum.
func TestOffsetSelectorParsesSums(t *testing.T) {
	sumExpr := WeekdayForecastRequest(`sum(acm_rs:cluster:cpu_usage{cluster="c",profile="P95"})`)
	assert.NotContains(t, sumExpr, ") offset")
	assert.Contains(t, sumExpr, `sum(acm_rs:cluster:cpu_usage{cluster="c",profile="P95"} offset 7d)`)

	byExpr := WeekdayLast(`sum by (namespace) (acm_rs:namespace:cpu_usage{cluster="c",profile="P95"})`)
	assert.NotContains(t, byExpr, ") offset")
	assert.Contains(t, byExpr, `sum by (namespace) (acm_rs:namespace:cpu_usage{cluster="c",profile="P95"} offset 7d)`)
}

// TestForecastBandQuery verifies usage is divided by the weekday forecast.
func TestForecastBandQuery(t *testing.T) {
	selector := `acm_rs:cluster:memory_usage{cluster="$cluster",profile="Max OverAll"}`
	expr := ForecastBandQuery(selector)
	assert.True(t, strings.HasPrefix(expr, "("+selector+") / ("))
	assert.Contains(t, expr, "offset 28d")
}
