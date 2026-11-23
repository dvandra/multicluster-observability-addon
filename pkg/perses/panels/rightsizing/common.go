// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"encoding/json"

	"github.com/perses/community-mixins/pkg/dashboards"
	commonSdk "github.com/perses/perses/go-sdk/common"
	"github.com/perses/perses/go-sdk/panel"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	sdkquery "github.com/perses/perses/go-sdk/query"
	"github.com/perses/plugins/prometheus/sdk/go/query"
	statPanel "github.com/perses/plugins/statchart/sdk/go"
	tablePanel "github.com/perses/plugins/table/sdk/go"
)

// StatPanelConfig defines configuration for building a stat panel
type StatPanelConfig struct {
	Title       string
	Description string
	Query       string
	Unit        *string
	Decimals    int
	FontSize    int
	Thresholds  *commonSdk.Thresholds
}

// instantQuerySpec extends PrometheusTimeSeriesQuery with instant:true so StatChart
// panels call /api/v1/query once instead of query_range across hundreds of steps.
// The pinned SDK (prometheus plugin v0.57.1) does not expose Instant yet; newer
// Perses/COO plugins honor this field as a per-query override of the panel mode.
type instantQuerySpec struct {
	query.PluginSpec
	Instant bool `json:"instant"`
}

// BuildStatPanel creates a stat panel with the given configuration.
// Queries are forced to instant mode so max_over_time(...[$days:]) expressions
// evaluate once at the dashboard range end (matching Grafana and Table panels).
func BuildStatPanel(datasourceName string, cfg StatPanelConfig) panelgroup.Option {
	opts := []statPanel.Option{
		statPanel.Calculation("last-number"),
		statPanel.Format(commonSdk.Format{
			Unit:          cfg.Unit,
			DecimalPlaces: cfg.Decimals,
		}),
		statPanel.ValueFontSize(cfg.FontSize),
	}
	if cfg.Thresholds != nil {
		opts = append(opts, statPanel.Thresholds(*cfg.Thresholds))
	}
	return panelgroup.AddPanel(cfg.Title,
		panel.Description(cfg.Description),
		statPanel.Chart(opts...),
		panel.AddQuery(instantPromQL(cfg.Query, datasourceName)),
	)
}

// instantPromQL builds a PrometheusTimeSeriesQuery that forces instant evaluation.
func instantPromQL(expr, datasourceName string) sdkquery.Option {
	base := query.PromQL(expr, dashboards.AddQueryDataSource(datasourceName))
	if base.Error != nil {
		return base
	}
	raw, err := json.Marshal(base.Plugin.Spec)
	if err != nil {
		base.Error = err
		return base
	}
	var spec query.PluginSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		base.Error = err
		return base
	}
	base.Plugin.Spec = instantQuerySpec{
		PluginSpec: spec,
		Instant:    true,
	}
	return base
}

// DataLink adds a clickable hyperlink to a table column for drill-down navigation.
// The Go SDK's tablePanel.ColumnSettings does not include this field, so we extend
// it with a wrapper type that serializes the extra `dataLink` JSON property.
type DataLink struct {
	OpenNewTab bool   `json:"openNewTab"`
	Title      string `json:"title"`
	URL        string `json:"url"`
}

// ColumnSettingsWithLink extends the SDK ColumnSettings with an optional DataLink.
type ColumnSettingsWithLink struct {
	tablePanel.ColumnSettings
	DataLink *DataLink `json:"dataLink,omitempty"`
}

// TablePluginSpec mirrors the SDK's PluginSpec but uses ColumnSettingsWithLink.
type TablePluginSpec struct {
	Density         tablePanel.Density        `json:"density,omitempty"`
	ColumnSettings  []ColumnSettingsWithLink  `json:"columnSettings,omitempty"`
	CellSettings    []tablePanel.CellSettings `json:"cellSettings,omitempty"`
	Transforms      []commonSdk.Transform     `json:"transforms,omitempty"`
	EnableFiltering bool                      `json:"enableFiltering,omitempty"`
}

// TableWithLinks creates a panel.Option that builds a Table plugin spec
// supporting dataLink on columns (which the upstream SDK does not expose).
func TableWithLinks(spec TablePluginSpec) panel.Option {
	return func(builder *panel.Builder) error {
		builder.Spec.Plugin.Kind = "Table"
		builder.Spec.Plugin.Spec = spec
		return nil
	}
}
