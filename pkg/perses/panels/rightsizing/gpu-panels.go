// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"fmt"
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

// gpuDevicesQuery is GPU utilization converted to devices in use.
// DCGM reports each device as 0-100, so dividing the sum by 100 is a device count.
func gpuDevicesQuery(metric string) string {
	return wlStatWindow(metric, gpuSelector) + " / 100"
}

// gpuUtilQuery is the average utilization as a 0-1 ratio.
// DCGM percents are 0-100, so the ratio is divided by 100 before PercentDecimalUnit.
func gpuUtilQuery(usage, request string) string {
	return "(" + wlStatWindow(usage, gpuSelector) + " / " + wlStatWindow(request, gpuSelector) + ") / 100"
}

func gpuDeviceChart() panel.Option {
	return timeSeriesPanel.Chart(
		timeSeriesPanel.WithYAxis(timeSeriesPanel.YAxis{
			Format: &commonSdk.Format{Unit: &dashboards.DecimalUnit, DecimalPlaces: 2},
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
		expr := metric.metric
		if !stringsHasParen(expr) {
			expr = wlTable(expr, gpuSelector, by)
		}
		queries = append(queries, panel.AddQuery(query.PromQL(
			expr,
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

func stringsHasParen(s string) bool {
	for _, r := range s {
		if r == '(' {
			return true
		}
	}
	return false
}

// GPUNamespaceDevicesPanel renders GPU devices in use, not the utilization percent.
func GPUNamespaceDevicesPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Usage", Description: "GPU devices in use. Each device contributes its utilization percent divided by 100.",
		Query: gpuDevicesQuery("acm_rs:namespace:gpu_usage"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUNamespaceRecommendationPanel renders the namespace GPU recommendation as a device count.
func GPUNamespaceRecommendationPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Recommendation", Description: "Recommended GPU devices across namespaces in the selected cluster.",
		Query: gpuDevicesQuery("acm_rs:namespace:gpu_recommendation"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUNamespaceUsagePanel renders average GPU utilization as a percent.
func GPUNamespaceUsagePanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Utilization", Description: "Average GPU utilization. Summed device percents divided by requested devices.",
		Query: gpuUtilQuery("acm_rs:namespace:gpu_usage", "acm_rs:namespace:gpu_request"), Unit: &dashboards.PercentDecimalUnit, Decimals: 1, FontSize: 40, Thresholds: nsUtilizationThreshold,
	})
}

// GPUNamespaceRequestPanel renders the namespace GPU request stat.
func GPUNamespaceRequestPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Request",
		"GPU devices requested across namespaces in the selected cluster.",
		"acm_rs:namespace:gpu_request", &dashboards.DecimalUnit, 0)
}

// GPUNamespacePowerPanel renders the namespace GPU power stat.
func GPUNamespacePowerPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Power (W)",
		"GPU power draw in watts across namespaces in the selected cluster.",
		"acm_rs:namespace:gpu_power_usage_watts", &dashboards.DecimalUnit, 1)
}

// GPUTopNamespacesPanel renders the top namespaces by GPU utilization.
func GPUTopNamespacesPanel(datasource string) panelgroup.Option {
	return panelgroup.AddPanel("GPU Usage of Top Namespaces",
		panel.Description("GPU devices in use for the top 20 namespaces"),
		gpuDeviceChart(),
		panel.AddQuery(query.PromQL(
			`topk(20, sum by (namespace) (acm_rs:namespace:gpu_usage{`+gpuSelector+`}) / 100)`,
			dashboards.AddQueryDataSource(datasource),
			query.SeriesNameFormat("{{namespace}}"),
		)),
	)
}

// GPUNamespaceTablePanel renders the per-namespace GPU right-sizing table.
func GPUNamespaceTablePanel(datasource string) panelgroup.Option {
	return gpuTable("GPU Namespace Table",
		"GPU devices in use, utilization, request, recommendation, type, and power per namespace and GPU model.",
		datasource, "namespace, modelName", []string{"namespace", "modelName"},
		[]ColumnSettingsWithLink{
			nsTblCol("namespace", "Namespace", tablePanel.LeftAlign, nil),
			nsTblCol("modelName", "GPU Type", tablePanel.LeftAlign, nil),
		},
		gpuTableMetrics("namespace", "namespace"),
	)
}

// GPUWorkloadDevicesPanel renders workload GPU devices in use.
func GPUWorkloadDevicesPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Usage", Description: "GPU devices in use across workloads. Each device contributes its utilization percent divided by 100.",
		Query: gpuDevicesQuery("acm_rs:workload:gpu_usage"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUWorkloadRecommendationPanel renders the workload GPU recommendation as a device count.
func GPUWorkloadRecommendationPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Recommendation", Description: "Recommended GPU devices across workloads in the selected cluster.",
		Query: gpuDevicesQuery("acm_rs:workload:gpu_recommendation"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUWorkloadUsagePanel renders average workload GPU utilization as a percent.
func GPUWorkloadUsagePanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Utilization", Description: "Average GPU utilization across workloads. Summed device percents divided by requested devices.",
		Query: gpuUtilQuery("acm_rs:workload:gpu_usage", "acm_rs:workload:gpu_request"), Unit: &dashboards.PercentDecimalUnit, Decimals: 1, FontSize: 40, Thresholds: nsUtilizationThreshold,
	})
}

// GPUWorkloadRequestPanel renders the workload GPU request stat.
func GPUWorkloadRequestPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Request",
		"GPU devices requested across workloads in the selected cluster.",
		"acm_rs:workload:gpu_request", &dashboards.DecimalUnit, 0)
}

// GPUWorkloadPowerPanel renders workload GPU power in watts.
func GPUWorkloadPowerPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Power (W)",
		"GPU power draw in watts across workloads in the selected cluster.",
		"acm_rs:workload:gpu_power_usage_watts", &dashboards.DecimalUnit, 1)
}

// GPUWorkloadMemoryPanel renders the workload GPU memory stat.
func GPUWorkloadMemoryPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Memory Used",
		"GPU framebuffer in use across workloads in the selected cluster.",
		"acm_rs:workload:gpu_memory_used", &dashboards.BytesUnit, 1)
}

// GPUTopWorkloadsPanel renders the top workloads by GPU utilization.
func GPUTopWorkloadsPanel(datasource string) panelgroup.Option {
	return panelgroup.AddPanel("GPU Usage of Top Workloads",
		panel.Description("GPU devices in use for the top 20 workloads"),
		gpuDeviceChart(),
		panel.AddQuery(query.PromQL(
			`topk(20, sum by (namespace, workload, workload_type) (acm_rs:workload:gpu_usage{`+gpuSelector+`}) / 100)`,
			dashboards.AddQueryDataSource(datasource),
			query.SeriesNameFormat("{{namespace}}/{{workload}} ({{workload_type}})"),
		)),
	)
}

// GPUWorkloadTablePanel renders the per-workload GPU right-sizing table.
func GPUWorkloadTablePanel(datasource string) panelgroup.Option {
	return gpuTable("GPU Workload Table",
		"GPU devices in use, utilization, request, recommendation, type, and power per workload and GPU model.",
		datasource, "namespace, workload, workload_type, modelName", []string{"namespace", "workload", "workload_type", "modelName"},
		[]ColumnSettingsWithLink{
			nsTblCol("namespace", "Namespace", tablePanel.LeftAlign, nil),
			nsTblCol("workload", "Workload", tablePanel.LeftAlign, nil),
			nsTblCol("workload_type", "Type", tablePanel.LeftAlign, nil),
			nsTblCol("modelName", "GPU Type", tablePanel.LeftAlign, nil),
		},
		gpuTableMetrics("workload", "namespace, workload, workload_type"),
	)
}

// GPUVMDevicesPanel renders VM GPU devices in use.
func GPUVMDevicesPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Usage", Description: "GPU devices in use by virtual machines. Each device contributes its utilization percent divided by 100.",
		Query: gpuDevicesQuery("acm_rs:vm:gpu_usage"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUVMUsagePanel renders average VM GPU utilization as a percent.
func GPUVMUsagePanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Utilization", Description: "Average GPU utilization of virtual machines. Summed device percents divided by requested devices.",
		Query: gpuUtilQuery("acm_rs:vm:gpu_usage", "acm_rs:vm:gpu_request"), Unit: &dashboards.PercentDecimalUnit, Decimals: 1, FontSize: 40, Thresholds: nsUtilizationThreshold,
	})
}

// GPUVMRequestPanel renders VM GPU devices requested.
func GPUVMRequestPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Request",
		"GPU devices requested by virtual machines in the selected cluster.",
		"acm_rs:vm:gpu_request", &dashboards.DecimalUnit, 2)
}

// GPUVMRecommendationPanel renders the VM GPU recommendation as a device count.
func GPUVMRecommendationPanel(datasource string) panelgroup.Option {
	return BuildStatPanel(datasource, StatPanelConfig{
		Title: "GPU Recommendation", Description: "Recommended GPU devices for virtual machines in the selected cluster.",
		Query: gpuDevicesQuery("acm_rs:vm:gpu_recommendation"), Unit: &dashboards.DecimalUnit, Decimals: 2, FontSize: 40, Thresholds: nsStatThreshold,
	})
}

// GPUVMPowerPanel renders VM GPU power in watts.
func GPUVMPowerPanel(datasource string) panelgroup.Option {
	return gpuStat(datasource, "GPU Power (W)",
		"GPU power draw in watts of virtual machines in the selected cluster.",
		"acm_rs:vm:gpu_power_usage_watts", &dashboards.DecimalUnit, 1)
}

// GPUTopVMsPanel renders the top virtual machines by GPU devices in use.
func GPUTopVMsPanel(datasource string) panelgroup.Option {
	return panelgroup.AddPanel("GPU Usage of Top Virtual Machines",
		panel.Description("GPU devices in use for the top 20 virtual machines"),
		gpuDeviceChart(),
		panel.AddQuery(query.PromQL(
			`topk(20, sum by (namespace, vm) (acm_rs:vm:gpu_usage{`+gpuSelector+`}) / 100)`,
			dashboards.AddQueryDataSource(datasource),
			query.SeriesNameFormat("{{namespace}}/{{vm}}"),
		)),
	)
}

// GPUVMTablePanel renders the per-VM GPU right-sizing table.
func GPUVMTablePanel(datasource string) panelgroup.Option {
	return gpuTable("GPU Virtual Machine Table",
		"GPU devices in use, utilization, request, recommendation, type, and power per virtual machine and GPU model.",
		datasource, "namespace, vm, modelName", []string{"namespace", "vm", "modelName"},
		[]ColumnSettingsWithLink{
			nsTblCol("namespace", "Namespace", tablePanel.LeftAlign, nil),
			nsTblCol("vm", "Virtual Machine", tablePanel.LeftAlign, nil),
			nsTblCol("modelName", "GPU Type", tablePanel.LeftAlign, nil),
		},
		gpuTableMetrics("vm", "namespace, vm"),
	)
}

func gpuTableMetrics(level, entityBy string) []gpuColumn {
	prefix := "acm_rs:" + level + ":"
	modelBy := entityBy + ", modelName"
	model := wlTable(prefix+"gpu_model", gpuSelector, modelBy)
	spread := func(metric, scale string) string {
		value := wlTable(prefix+metric, gpuSelector, entityBy)
		if scale != "" {
			value += scale
		}
		return fmt.Sprintf(`(%s) * on (%s) group_left(modelName) (%s > bool 0)`, value, entityBy, model)
	}
	return []gpuColumn{
		{"GPU Usage", &dashboards.DecimalUnit, 2, model + " / 100"},
		{"GPU Utilization %", &dashboards.PercentDecimalUnit, 1, wlTable(prefix+"gpu_model_util", gpuSelector, modelBy) + " / 100"},
		{"GPU Request", &dashboards.DecimalUnit, 2, spread("gpu_request", "")},
		{"GPU Recommendation", &dashboards.DecimalUnit, 2, spread("gpu_recommendation", " / 100")},
		{"GPU Memory Used", &dashboards.BytesUnit, 1, spread("gpu_memory_used", "")},
		{"GPU Power (W)", &dashboards.DecimalUnit, 1, spread("gpu_power_usage_watts", "")},
	}
}
