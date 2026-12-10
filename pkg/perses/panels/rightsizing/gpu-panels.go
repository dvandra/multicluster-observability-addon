// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"strconv"

	"github.com/perses/community-mixins/pkg/dashboards"
	commonSdk "github.com/perses/perses/go-sdk/common"
	"github.com/perses/perses/go-sdk/panel"
	panelgroup "github.com/perses/perses/go-sdk/panel-group"
	"github.com/perses/plugins/prometheus/sdk/go/query"
	tablePanel "github.com/perses/plugins/table/sdk/go"
	timeSeriesPanel "github.com/perses/plugins/timeserieschart/sdk/go"
)

// gpuSelector scopes every GPU panel to the dashboard variables. Namespace uses
// a regex so "$__all" and multi-select both match, same as the workload panels.
const gpuSelector = `cluster="$cluster", profile="$profile", namespace=~"$namespace"`

func gpuStat(datasource, title, description, metric string, unit *string, decimals int) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title:       title,
		Description: description,
		Query:       wlStatWindow(metric, gpuSelector),
		Unit:        unit,
		Decimals:    decimals,
		FontSize:    40,
		Thresholds:  nsStatThreshold,
	})
}

// gpuPercentChart is the time-series style shared with the other right-sizing
// charts. GPU utilization is already a 0-100 percent, so the axis uses
// PercentUnit rather than the 0-1 ratio unit used for CPU.
func gpuPercentChart() panel.Option {
	return timeSeriesPanel.Chart(
		timeSeriesPanel.WithYAxis(timeSeriesPanel.YAxis{
			Format: &commonSdk.Format{Unit: &dashboards.PercentUnit, DecimalPlaces: 1},
		}),
		timeSeriesPanel.WithLegend(timeSeriesPanel.Legend{
			Position: timeSeriesPanel.BottomPosition,
			Mode:     timeSeriesPanel.ListMode,
		}),
		timeSeriesPanel.WithVisual(timeSeriesPanel.Visual{
			Display:      timeSeriesPanel.LineDisplay,
			ConnectNulls: true,
			LineWidth:    1.25,
			AreaOpacity:  0.4,
			PointRadius:  2.75,
		}),
	)
}

type gpuColumn struct {
	header string
	unit   *string
	places int
	metric string
}

func gpuTable(title, description, datasource, by string, joinCols []string, identity []ColumnSettingsWithLink, metrics []gpuColumn) panelgroup.Option {
	cols := []ColumnSettingsWithLink{{Name: "timestamp", Hide: true}}
	cols = append(cols, identity...)
	var queries []panel.Option
	for i, metric := range metrics {
		col := nsTblCol("value #"+strconv.Itoa(i+1), metric.header, tablePanel.RightAlign,
			&commonSdk.Format{Unit: metric.unit, DecimalPlaces: metric.places})
		if i == 0 {
			col.Sort = tablePanel.DescSort
		}
		cols = append(cols, col)
		queries = append(queries, panel.AddQuery(query.PromQL(
			wlTable(metric.metric, gpuSelector, by),
			dashboards.AddQueryDataSource(datasource),
		)))
	}
	options := []panel.Option{
		panel.Description(description),
		TableWithLinks(TablePluginSpec{
			ColumnSettings: cols,
			CellSettings: []tablePanel.CellSettings{
				{Condition: tablePanel.Condition{Kind: tablePanel.MiscConditionKind, Spec: &tablePanel.MiscConditionSpec{Value: tablePanel.NullValue}}, Text: "N/A"},
			},
			Transforms: []commonSdk.Transform{
				{Kind: commonSdk.MergeSeriesKind, Spec: commonSdk.MergeSeriesSpec{}},
				{Kind: commonSdk.JoinByColumValueKind, Spec: commonSdk.JoinByColumnValueSpec{Columns: joinCols}},
			},
			EnableFiltering: true,
		}),
	}
	options = append(options, queries...)
	return panelgroup.AddPanel(title, options...)
}

// GPUNamespaceRecommendationPanel renders the namespace GPU recommendation stat.
func GPUNamespaceRecommendationPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Recommendation",
		"Recommended GPU utilization across namespaces in the selected cluster.",
		"acm_rs:namespace:gpu_recommendation", &dashboards.PercentUnit, 1)
}

// GPUNamespaceUsagePanel renders the namespace GPU utilization stat.
func GPUNamespaceUsagePanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Utilization",
		"GPU utilization across namespaces in the selected cluster. DCGM reports each device as a percent, and this stat sums those percents.",
		"acm_rs:namespace:gpu_usage", &dashboards.PercentUnit, 1)
}

// GPUNamespaceRequestPanel renders the namespace GPU request stat.
func GPUNamespaceRequestPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Request",
		"GPU devices requested across namespaces in the selected cluster.",
		"acm_rs:namespace:gpu_request", &dashboards.DecimalUnit, 0)
}

// GPUNamespacePowerPanel renders the namespace GPU power stat.
func GPUNamespacePowerPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Power",
		"GPU power draw in watts across namespaces in the selected cluster.",
		"acm_rs:namespace:gpu_power_usage_watts", &dashboards.DecimalUnit, 0)
}

// GPUTopNamespacesPanel renders the top namespaces by GPU utilization.
func GPUTopNamespacesPanel(datasource string) panelgroup.Option {
	return panelgroup.AddPanel("GPU Utilization of Top Namespaces",
		panel.Description("GPU utilization of the top 20 namespaces"),
		gpuPercentChart(),
		panel.AddQuery(query.PromQL(
			`topk(20, sum by (namespace) (acm_rs:namespace:gpu_usage{`+gpuSelector+`}))`,
			dashboards.AddQueryDataSource(datasource),
			query.SeriesNameFormat("{{namespace}}"),
		)),
	)
}

// GPUNamespaceTablePanel renders the per-namespace GPU right-sizing table.
func GPUNamespaceTablePanel(datasource string) panelgroup.Option {
	return gpuTable("GPU Namespace Table",
		"GPU utilization, request, recommendation, memory, and power per namespace.",
		datasource, "namespace", []string{"namespace"},
		[]ColumnSettingsWithLink{
			nsTblCol("namespace", "Namespace", tablePanel.LeftAlign, nil),
		},
		gpuTableMetrics("namespace"),
	)
}

// GPUWorkloadRecommendationPanel renders the workload GPU recommendation stat.
func GPUWorkloadRecommendationPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Recommendation",
		"Recommended GPU utilization across workloads in the selected cluster.",
		"acm_rs:workload:gpu_recommendation", &dashboards.PercentUnit, 1)
}

// GPUWorkloadUsagePanel renders the workload GPU utilization stat.
func GPUWorkloadUsagePanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Utilization",
		"GPU utilization across workloads in the selected cluster. DCGM reports each device as a percent, and this stat sums those percents.",
		"acm_rs:workload:gpu_usage", &dashboards.PercentUnit, 1)
}

// GPUWorkloadRequestPanel renders the workload GPU request stat.
func GPUWorkloadRequestPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Request",
		"GPU devices requested across workloads in the selected cluster.",
		"acm_rs:workload:gpu_request", &dashboards.DecimalUnit, 0)
}

// GPUWorkloadMemoryPanel renders the workload GPU memory stat.
func GPUWorkloadMemoryPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Memory Used",
		"GPU framebuffer in use across workloads in the selected cluster.",
		"acm_rs:workload:gpu_memory_used", &dashboards.BytesUnit, 1)
}

// GPUTopWorkloadsPanel renders the top workloads by GPU utilization.
func GPUTopWorkloadsPanel(datasource string) panelgroup.Option {
	return panelgroup.AddPanel("GPU Utilization of Top Workloads",
		panel.Description("GPU utilization of the top 20 workloads"),
		gpuPercentChart(),
		panel.AddQuery(query.PromQL(
			`topk(20, sum by (namespace, workload, workload_type) (acm_rs:workload:gpu_usage{`+gpuSelector+`}))`,
			dashboards.AddQueryDataSource(datasource),
			query.SeriesNameFormat("{{namespace}}/{{workload}} ({{workload_type}})"),
		)),
	)
}

// GPUWorkloadTablePanel renders the per-workload GPU right-sizing table.
func GPUWorkloadTablePanel(datasource string) panelgroup.Option {
	return gpuTable("GPU Workload Table",
		"GPU utilization, request, recommendation, memory, and power per workload.",
		datasource, "namespace, workload, workload_type", []string{"namespace", "workload", "workload_type"},
		[]ColumnSettingsWithLink{
			nsTblCol("namespace", "Namespace", tablePanel.LeftAlign, nil),
			nsTblCol("workload", "Workload", tablePanel.LeftAlign, nil),
			nsTblCol("workload_type", "Type", tablePanel.LeftAlign, nil),
		},
		gpuTableMetrics("workload"),
	)
}

func gpuTableMetrics(level string) []gpuColumn {
	prefix := "acm_rs:" + level + ":"
	return []gpuColumn{
		{"GPU Utilization %", &dashboards.PercentUnit, 1, prefix + "gpu_usage"},
		{"GPU Request", &dashboards.DecimalUnit, 0, prefix + "gpu_request"},
		{"GPU Recommendation", &dashboards.PercentUnit, 1, prefix + "gpu_recommendation"},
		{"GPU Memory Used", &dashboards.BytesUnit, 1, prefix + "gpu_memory_used"},
		{"GPU Memory Recommendation", &dashboards.BytesUnit, 1, prefix + "gpu_memory_recommendation"},
		{"GPU Power (W)", &dashboards.DecimalUnit, 0, prefix + "gpu_power_usage_watts"},
	}
}
