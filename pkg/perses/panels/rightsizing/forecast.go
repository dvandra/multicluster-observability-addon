// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"fmt"
	"strings"

	"github.com/perses/community-mixins/pkg/dashboards"
	commonSdk "github.com/perses/perses/go-sdk/common"
	"github.com/perses/perses/go-sdk/panel"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/plugins/prometheus/sdk/go/query"
	tablePanel "github.com/perses/plugins/table/sdk/go"
	timeSeriesPanel "github.com/perses/plugins/timeserieschart/sdk/go"
)

const (
	// forecastHeadroom is the default 110 recommendation percentage as a multiplier.
	// A repeated week then lands near 91% of the request.
	forecastHeadroom = "1.10"
	// forecastCap keeps the request at or below 1.25 times the typical weekday,
	// which is the 80% floor of the prediction band.
	forecastCap = "1.25"

	// CPUForecastProfile is the daily CPU profile the weekday forecast reads.
	CPUForecastProfile = "P95"
	// MemoryForecastProfile is the daily memory profile the weekday forecast reads.
	MemoryForecastProfile = "Max OverAll"

	// ForecastHistoryVar is the dashboard variable, in days, that limits same-weekday history.
	ForecastHistoryVar = "$history"
	// minForecastHistoryDays is the shortest history: the same weekday one week ago.
	minForecastHistoryDays = 7
	// maxForecastHistoryDays is the longest same-weekday offset the history variable can keep.
	maxForecastHistoryDays = 84
)

// ForecastBandThresholds colors usage/forecast below 80% red, 80–100% green, and above the forecast amber.
func ForecastBandThresholds() *commonSdk.Thresholds {
	return &commonSdk.Thresholds{
		Steps: []commonSdk.StepOption{
			{Value: 0, Color: "#E02F44"},
			{Value: 0.8, Color: "#73BF69"},
			{Value: 1.0, Color: "#E0B400"},
		},
	}
}

// WeekdayHistory returns the median of the same weekday at every 7 days inside $history.
// Offsets older than $history are dropped. A series with no offset history yet falls back to its current value.
func WeekdayHistory(selector string) string {
	samples := make([]string, 0, maxForecastHistoryDays/minForecastHistoryDays)
	for days := minForecastHistoryDays; days <= maxForecastHistoryDays; days += minForecastHistoryDays {
		samples = append(samples, weekdaySample(selector, days))
	}
	return fmt.Sprintf(`(quantile without (ago) (0.5, %s) or (%s))`, strings.Join(samples, " or "), selector)
}

// WeekdayLast returns the selector one week ago, or the current value when that week is missing.
func WeekdayLast(selector string) string {
	return fmt.Sprintf(`(%s or (%s))`, offsetSelector(selector, "7d"), selector)
}

// WeekdayForecastRequest returns 10% above the higher of the selected-history median and last week,
// capped at 25% above the median. $history chooses 7, 30, or a longer day window.
func WeekdayForecastRequest(selector string) string {
	hist := WeekdayHistory(selector)
	last := WeekdayLast(selector)
	top := fmt.Sprintf(`(%s + clamp_min(%s - %s, 0))`, hist, last, hist)
	return fmt.Sprintf(`((%s * %s) - clamp_min((%s * %s) - (%s * %s), 0))`,
		top, forecastHeadroom, top, forecastHeadroom, hist, forecastCap)
}

// weekdaySample labels one same-weekday offset and keeps it only when $history covers that many days.
// The source-label regex matches an empty profile too, so a summed series still gets an ago label.
func weekdaySample(selector string, days int) string {
	return fmt.Sprintf(`(label_replace(%s, "ago", "%d", "profile", ".*") and on() (vector(%s) >= %d))`,
		offsetSelector(selector, fmt.Sprintf("%dd", days)), days, ForecastHistoryVar, days)
}

// offsetSelector reads one daily sample from duration ago.
// offset is legal on a range selector, and illegal on sum(...): that is the
// "offset modifier must be preceded by an instant vector selector" parse error.
// last_over_time over 1d also finds the daily profile sample. A bare offset
// only looks back 5 minutes, so a series recorded once a day is usually empty.
func offsetSelector(selector, duration string) string {
	return wrapSum(selector, func(inner string) string {
		return fmt.Sprintf(`last_over_time(%s[1d] offset %s)`, inner, duration)
	})
}

// wrapSum keeps sum and sum by around inner, so the offset stays on the selector.
func wrapSum(selector string, innerFn func(string) string) string {
	if strings.HasPrefix(selector, "sum(") && strings.HasSuffix(selector, ")") {
		inner := selector[len("sum(") : len(selector)-1]
		return "sum(" + wrapSum(inner, innerFn) + ")"
	}
	const byPrefix = "sum by ("
	if strings.HasPrefix(selector, byPrefix) {
		split := strings.Index(selector, ") (")
		if split > 0 && strings.HasSuffix(selector, ")") {
			by := selector[:split+1]
			inner := selector[split+len(") (") : len(selector)-1]
			return by + " (" + wrapSum(inner, innerFn) + ")"
		}
	}
	return innerFn(selector)
}

// ForecastBandCellSettings colors a usage/forecast ratio below 80% red, 80–100% green, and above the forecast amber.
func ForecastBandCellSettings() []tablePanel.CellSettings {
	return []tablePanel.CellSettings{
		{Condition: tablePanel.Condition{Kind: tablePanel.RangeConditionKind, Spec: &tablePanel.RangeConditionSpec{Min: 0.8, Max: 1}}, TextColor: "#73BF69"},
		{Condition: tablePanel.Condition{Kind: tablePanel.RangeConditionKind, Spec: &tablePanel.RangeConditionSpec{Min: 1}}, TextColor: "#E0B400"},
		{Condition: tablePanel.Condition{Kind: tablePanel.RangeConditionKind, Spec: &tablePanel.RangeConditionSpec{Max: 0.8}}, TextColor: "#E02F44"},
	}
}

// ForecastUsageSelector builds the daily profile selector the forecast reads.
func ForecastUsageSelector(metric, matcher string) string {
	if matcher == "" {
		return metric
	}
	return fmt.Sprintf(`%s{%s}`, metric, matcher)
}

// ForecastBandQuery divides current usage by the weekday forecast.
func ForecastBandQuery(selector string) string {
	return fmt.Sprintf(`(%s) / (%s)`, selector, WeekdayForecastRequest(selector))
}

// ForecastStatPanel renders one current value from a forecast query.
func ForecastStatPanel(datasourceName, title, description, promQL, unit string, decimals int, thresholds *commonSdk.Thresholds) panelgroup.Option {
	unitCopy := unit
	return BuildStatPanel(datasourceName, StatPanelConfig{
		Title:       title,
		Description: description,
		Query:       promQL,
		Unit:        &unitCopy,
		Decimals:    decimals,
		FontSize:    40,
		Thresholds:  thresholds,
	})
}

// ForecastCompareChart plots usage, the forecast request, and 80% of that request.
// decimals 0 omits decimal places so CPU cores use Perses auto precision.
func ForecastCompareChart(datasourceName, title, description, usage, forecast, unit string, decimals int) panelgroup.Option {
	format := &commonSdk.Format{Unit: &unit}
	if decimals > 0 {
		format.DecimalPlaces = decimals
	}
	return panelgroup.AddPanel(title,
		panel.Description(description),
		timeSeriesPanel.Chart(
			timeSeriesPanel.WithYAxis(timeSeriesPanel.YAxis{
				Show:   true,
				Format: format,
			}),
			timeSeriesPanel.WithLegend(timeSeriesPanel.Legend{
				Position: timeSeriesPanel.BottomPosition,
				Mode:     timeSeriesPanel.ListMode,
			}),
			timeSeriesPanel.WithVisual(timeSeriesPanel.Visual{
				Display:      timeSeriesPanel.LineDisplay,
				ConnectNulls: true,
				LineWidth:    1.5,
			}),
			timeSeriesPanel.WithQuerySettings([]timeSeriesPanel.QuerySettingsItem{
				{QueryIndex: 0, ColorMode: timeSeriesPanel.FixedMode, ColorValue: "#3274D9", AreaOpacity: 0.15},
				{QueryIndex: 1, ColorMode: timeSeriesPanel.FixedMode, ColorValue: "#73BF69"},
				{QueryIndex: 2, ColorMode: timeSeriesPanel.FixedMode, ColorValue: "#8E8E8E", LineStyle: "dashed"},
			}),
		),
		panel.AddQuery(query.PromQL(usage, dashboards.AddQueryDataSource(datasourceName), query.SeriesNameFormat("Usage"))),
		panel.AddQuery(query.PromQL(forecast, dashboards.AddQueryDataSource(datasourceName), query.SeriesNameFormat("Forecast"))),
		panel.AddQuery(query.PromQL(fmt.Sprintf(`(%s) * 0.8`, forecast), dashboards.AddQueryDataSource(datasourceName), query.SeriesNameFormat("80% of forecast"))),
	)
}

// ForecastEntityTable shows usage, forecast, and usage/forecast for each entity.
func ForecastEntityTable(datasourceName, title, description string, labelCols []ColumnSettingsWithLink, joinCols []string, queries ...string) panelgroup.Option {
	cols := []ColumnSettingsWithLink{{ColumnSettings: tablePanel.ColumnSettings{Name: "timestamp", Hide: true}}}
	cols = append(cols, labelCols...)
	opts := []panel.Option{
		panel.Description(description),
		TableWithLinks(TablePluginSpec{
			ColumnSettings:  cols,
			EnableFiltering: true,
			Transforms: []commonSdk.Transform{
				{Kind: commonSdk.MergeSeriesKind, Spec: commonSdk.MergeSeriesSpec{}},
				{Kind: commonSdk.JoinByColumValueKind, Spec: commonSdk.JoinByColumnValueSpec{Columns: joinCols}},
			},
			CellSettings: []tablePanel.CellSettings{
				{Condition: tablePanel.Condition{Kind: tablePanel.MiscConditionKind, Spec: &tablePanel.MiscConditionSpec{Value: tablePanel.NullValue}}, Text: "N/A"},
			},
		}),
	}
	for _, q := range queries {
		opts = append(opts, panel.AddQuery(query.PromQL(q, dashboards.AddQueryDataSource(datasourceName))))
	}
	return panelgroup.AddPanel(title, opts...)
}
