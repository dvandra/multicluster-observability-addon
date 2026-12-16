// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"fmt"
	"time"

	"github.com/perses/community-mixins/pkg/dashboards"
	"github.com/perses/community-mixins/pkg/promql"
	commonSdk "github.com/perses/perses/go-sdk/common"
	"github.com/perses/perses/go-sdk/dashboard"
	listVar "github.com/perses/perses/go-sdk/variable/list-variable"
	labelValuesVar "github.com/perses/plugins/prometheus/sdk/go/variable/label-values"
	staticListVar "github.com/perses/plugins/staticlistvariable/sdk/go"
	tablePanel "github.com/perses/plugins/table/sdk/go"
	acmHelpers "github.com/stolostron/multicluster-observability-addon/pkg/perses/dashboards/acm"
	panels "github.com/stolostron/multicluster-observability-addon/pkg/perses/panels/rightsizing"
)

const (
	forecastChartDescription = "Usage, the forecast request, and 80% of that request. The forecast is the same weekday inside History, plus 10% headroom, and never more than 25% above that typical day."
	forecastBandDescription  = "Usage divided by the forecast. Green is 80% to 100%."
	cpuUsageDescription      = "Today's CPU P95 for the current selection."
	cpuForecastDescription   = "CPU request from the same weekday in History, plus 10% headroom, capped at 25%."
	memUsageDescription      = "Today's memory max for the current selection."
	memForecastDescription   = "Memory request from the same weekday in History, plus 10% headroom, capped at 25%."
	forecastTableDescription = "One row per selected namespace or VM. Green cells are inside 80% to 100% of the forecast."
)

// forecastUsageColor matches the usage line on the comparison chart.
var forecastUsageColor = &commonSdk.Thresholds{Steps: []commonSdk.StepOption{{Value: 0, Color: "#3274D9"}}}

// forecastRequestColor matches the forecast line on the comparison chart.
var forecastRequestColor = &commonSdk.Thresholds{Steps: []commonSdk.StepOption{{Value: 0, Color: "#73BF69"}}}

// BuildClusterForecast creates the cluster CPU and memory weekday-forecast dashboard.
func BuildClusterForecast(project string, datasource string, _ string) (dashboard.Builder, error) {
	cpu := forecastTotal(forecastSelector("acm_rs:cluster:cpu_usage", `cluster="$cluster"`, panels.CPUForecastProfile))
	mem := forecastTotal(forecastSelector("acm_rs:cluster:memory_usage", `cluster="$cluster"`, panels.MemoryForecastProfile))
	return dashboard.New("acm-rs-cluster-forecast",
		dashboard.ProjectName(project),
		dashboard.Name("ACM Right-Sizing Cluster Forecast"),
		dashboard.Duration(time.Hour*24*30),
		forecastClusterVar(datasource, "acm_rs:cluster:cpu_usage"),
		forecastHistoryVar(),
		forecastResourceGroups(datasource, cpu, mem),
	)
}

// BuildNamespaceForecast creates the namespace weekday-forecast dashboard.
func BuildNamespaceForecast(project string, datasource string, _ string) (dashboard.Builder, error) {
	match := `cluster="$cluster",namespace=~"$namespace"`
	cpu := forecastTotal(forecastSelector("acm_rs:namespace:cpu_usage", match, panels.CPUForecastProfile))
	mem := forecastTotal(forecastSelector("acm_rs:namespace:memory_usage", match, panels.MemoryForecastProfile))
	cpuTable := forecastBy(forecastSelector("acm_rs:namespace:cpu_usage", match, panels.CPUForecastProfile), "namespace")
	memTable := forecastBy(forecastSelector("acm_rs:namespace:memory_usage", match, panels.MemoryForecastProfile), "namespace")
	return dashboard.New("acm-rs-namespace-forecast",
		dashboard.ProjectName(project),
		dashboard.Name("ACM Right-Sizing Namespace Forecast"),
		dashboard.Duration(time.Hour*24*30),
		forecastClusterVar(datasource, "acm_rs:namespace:cpu_usage"),
		forecastHistoryVar(),
		forecastNamespaceVar(datasource, `acm_rs:namespace:cpu_usage{cluster="$cluster",profile="P95"}`),
		forecastEntityTable(datasource, "Namespaces", "Namespace forecast", []string{"namespace"},
			[]panels.ColumnSettingsWithLink{
				nsForecastCol("namespace", "Namespace", "Namespace in the selected cluster", nil, nil),
			},
			cpuTable, memTable,
		),
		forecastResourceGroups(datasource, cpu, mem),
	)
}

// BuildVMForecast creates the virtual machine weekday-forecast dashboard.
func BuildVMForecast(project string, datasource string, _ string) (dashboard.Builder, error) {
	match := `cluster="$cluster",namespace=~"$namespace",name=~"$vm"`
	cpu := forecastTotal(forecastSelector("acm_rs_vm:namespace:cpu_usage", match, panels.CPUForecastProfile))
	mem := forecastTotal(forecastSelector("acm_rs_vm:namespace:memory_usage", match, panels.MemoryForecastProfile))
	cpuTable := forecastBy(forecastSelector("acm_rs_vm:namespace:cpu_usage", match, panels.CPUForecastProfile), "namespace, name")
	memTable := forecastBy(forecastSelector("acm_rs_vm:namespace:memory_usage", match, panels.MemoryForecastProfile), "namespace, name")
	return dashboard.New("acm-rs-vm-forecast",
		dashboard.ProjectName(project),
		dashboard.Name("ACM Right-Sizing VM Forecast"),
		dashboard.Duration(time.Hour*24*30),
		forecastClusterVar(datasource, "acm_rs_vm:namespace:cpu_usage"),
		forecastHistoryVar(),
		forecastNamespaceVar(datasource, `acm_rs_vm:namespace:cpu_usage{cluster="$cluster",profile="P95"}`),
		forecastVMVar(datasource),
		forecastEntityTable(datasource, "Virtual machines", "VM forecast", []string{"namespace", "name"},
			[]panels.ColumnSettingsWithLink{
				nsForecastCol("namespace", "Namespace", "Namespace of the virtual machine", nil, nil),
				nsForecastCol("name", "VM", "Virtual machine name", nil, nil),
			},
			cpuTable, memTable,
		),
		forecastResourceGroups(datasource, cpu, mem),
	)
}

// forecastSelector builds a profile selector for one daily usage series.
func forecastSelector(metric, matcher, profile string) string {
	return panels.ForecastUsageSelector(metric, fmt.Sprintf(`%s,profile="%s"`, matcher, profile))
}

// forecastTotal sums a selector into one series for the stat panels and the comparison chart.
func forecastTotal(selector string) string {
	return fmt.Sprintf(`sum(%s)`, selector)
}

// forecastBy sums a selector by the labels that identify each table row.
func forecastBy(selector, by string) string {
	return fmt.Sprintf(`sum by (%s) (%s)`, by, selector)
}

// forecastClusterVar adds the cluster variable populated from metric.
func forecastClusterVar(datasource, metric string) dashboard.Option {
	return dashboard.AddVariable("cluster",
		listVar.List(
			labelValuesVar.PrometheusLabelValues("cluster",
				dashboards.AddVariableDatasource(datasource),
				labelValuesVar.Matchers(promql.SetLabelMatchers(metric, []promql.LabelMatcher{})),
			),
			listVar.DisplayName("Cluster"),
			listVar.DefaultValue("local-cluster"),
			listVar.AllowAllValue(false),
			listVar.AllowMultiple(false),
		),
	)
}

// forecastHistoryVar adds the lookback, in days, used for the next-day same-weekday forecast.
func forecastHistoryVar() dashboard.Option {
	return dashboard.AddVariable("history",
		listVar.List(
			staticListVar.StaticList(
				staticListVar.Values("7", "14", "30", "60", "90"),
			),
			listVar.DisplayName("History (days)"),
			listVar.DefaultValue("30"),
			listVar.AllowAllValue(false),
			listVar.AllowMultiple(false),
		),
	)
}

// forecastNamespaceVar adds a multi-value namespace variable.
func forecastNamespaceVar(datasource, matcher string) dashboard.Option {
	return dashboard.AddVariable("namespace",
		listVar.List(
			labelValuesVar.PrometheusLabelValues("namespace",
				dashboards.AddVariableDatasource(datasource),
				labelValuesVar.Matchers(promql.SetLabelMatchers(matcher, []promql.LabelMatcher{})),
			),
			listVar.DisplayName("Namespace"),
			listVar.DefaultValue("$__all"),
			listVar.AllowAllValue(true),
			listVar.AllowMultiple(true),
		),
	)
}

// forecastVMVar adds a multi-value VM variable from the VM name label.
func forecastVMVar(datasource string) dashboard.Option {
	return dashboard.AddVariable("vm",
		listVar.List(
			labelValuesVar.PrometheusLabelValues("name",
				dashboards.AddVariableDatasource(datasource),
				labelValuesVar.Matchers(promql.SetLabelMatchers(
					`acm_rs_vm:namespace:cpu_usage{cluster="$cluster",namespace=~"$namespace",profile="P95"}`,
					[]promql.LabelMatcher{},
				)),
			),
			listVar.DisplayName("VM"),
			listVar.DefaultValue("$__all"),
			listVar.AllowAllValue(true),
			listVar.AllowMultiple(true),
		),
	)
}

// forecastResourceGroups adds the CPU and memory sections, each with stats beside the comparison chart.
func forecastResourceGroups(datasource, cpuSelector, memSelector string) dashboard.Option {
	return func(builder *dashboard.Builder) error {
		if err := forecastSection(datasource, "CPU", cpuSelector, dashboards.DecimalUnit, 0, cpuUsageDescription, cpuForecastDescription)(builder); err != nil {
			return err
		}
		return forecastSection(datasource, "Memory", memSelector, dashboards.BytesUnit, 2, memUsageDescription, memForecastDescription)(builder)
	}
}

// forecastSection places usage, forecast, and the band beside one comparison chart.
func forecastSection(datasource, resource, selector, unit string, decimals int, usageDesc, forecastDesc string) dashboard.Option {
	return acmHelpers.AddCustomPanelGroup(resource,
		[]acmHelpers.GridItem{
			{X: 0, Y: 0, W: 6, H: 4},
			{X: 0, Y: 4, W: 6, H: 4},
			{X: 0, Y: 8, W: 6, H: 4},
			{X: 6, Y: 0, W: 18, H: 12},
		},
		panels.ForecastStatPanel(datasource, resource+" usage", usageDesc, selector, unit, decimals, forecastUsageColor),
		panels.ForecastStatPanel(datasource, resource+" forecast", forecastDesc, panels.WeekdayForecastRequest(selector), unit, decimals, forecastRequestColor),
		panels.ForecastStatPanel(datasource, resource+" vs forecast", forecastBandDescription, panels.ForecastBandQuery(selector), dashboards.PercentDecimalUnit, 1, panels.ForecastBandThresholds()),
		panels.ForecastCompareChart(datasource, resource+" usage and forecast", forecastChartDescription, selector, panels.WeekdayForecastRequest(selector), unit, decimals),
	)
}

// forecastEntityTable adds a per-entity usage, forecast, and band table.
func forecastEntityTable(datasource, groupTitle, title string, joinCols []string, labels []panels.ColumnSettingsWithLink, cpuSelector, memSelector string) dashboard.Option {
	cpuBand := nsForecastCol("value #3", "CPU vs forecast", forecastBandDescription, &commonSdk.Format{Unit: &dashboards.PercentDecimalUnit, DecimalPlaces: 1}, panels.ForecastBandCellSettings())
	cpuBand.Sort = tablePanel.DescSort
	cols := append([]panels.ColumnSettingsWithLink{}, labels...)
	cols = append(cols,
		nsForecastCol("value #1", "CPU usage", cpuUsageDescription, &commonSdk.Format{Unit: &dashboards.DecimalUnit}, nil),
		nsForecastCol("value #2", "CPU forecast", cpuForecastDescription, &commonSdk.Format{Unit: &dashboards.DecimalUnit}, nil),
		cpuBand,
		nsForecastCol("value #4", "Memory usage", memUsageDescription, &commonSdk.Format{Unit: &dashboards.BytesUnit, DecimalPlaces: 2}, nil),
		nsForecastCol("value #5", "Memory forecast", memForecastDescription, &commonSdk.Format{Unit: &dashboards.BytesUnit, DecimalPlaces: 2}, nil),
		nsForecastCol("value #6", "Memory vs forecast", forecastBandDescription, &commonSdk.Format{Unit: &dashboards.PercentDecimalUnit, DecimalPlaces: 1}, panels.ForecastBandCellSettings()),
	)
	return acmHelpers.AddCustomPanelGroup(groupTitle,
		[]acmHelpers.GridItem{{X: 0, Y: 0, W: 24, H: 12}},
		panels.ForecastEntityTable(datasource, title, forecastTableDescription, cols, joinCols,
			cpuSelector,
			panels.WeekdayForecastRequest(cpuSelector),
			panels.ForecastBandQuery(cpuSelector),
			memSelector,
			panels.WeekdayForecastRequest(memSelector),
			panels.ForecastBandQuery(memSelector),
		),
	)
}

// nsForecastCol builds one forecast table column.
func nsForecastCol(name, header, headerDesc string, format *commonSdk.Format, cells []tablePanel.CellSettings) panels.ColumnSettingsWithLink {
	align := tablePanel.RightAlign
	if format == nil {
		align = tablePanel.LeftAlign
	}
	return panels.ColumnSettingsWithLink{ColumnSettings: tablePanel.ColumnSettings{
		Name: name, Header: header, HeaderDescription: headerDesc, Align: align, Format: format,
		EnableSorting: true, CellSettings: cells,
	}}
}
