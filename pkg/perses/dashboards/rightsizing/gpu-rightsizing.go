// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"time"

	"github.com/perses/community-mixins/pkg/dashboards"
	"github.com/perses/community-mixins/pkg/promql"
	"github.com/perses/perses/go-sdk/dashboard"
	listVar "github.com/perses/perses/go-sdk/variable/list-variable"
	labelValuesVar "github.com/perses/plugins/prometheus/sdk/go/variable/label-values"
	staticListVar "github.com/perses/plugins/staticlistvariable/sdk/go"
	acmHelpers "github.com/stolostron/multicluster-observability-addon/pkg/perses/dashboards/acm"
	panels "github.com/stolostron/multicluster-observability-addon/pkg/perses/panels/rightsizing"
)

// gpuSectionGrid is the same arrangement as the workload right-sizing sections:
// a stat row, a full-width trend, then the right-sizing table.
func gpuSectionGrid() []acmHelpers.GridItem {
	return []acmHelpers.GridItem{
		{X: 0, Y: 0, W: 5, H: 4},
		{X: 5, Y: 0, W: 5, H: 4},
		{X: 10, Y: 0, W: 5, H: 4},
		{X: 15, Y: 0, W: 5, H: 4},
		{X: 20, Y: 0, W: 4, H: 4},
		{X: 0, Y: 4, W: 24, H: 16},
		{X: 0, Y: 20, W: 24, H: 10},
	}
}

func withGPUNamespaceSection(datasource string) dashboard.Option {
	return acmHelpers.AddCustomPanelGroup("GPU",
		gpuSectionGrid(),
		panels.GPUNamespaceDevicesPanel(datasource),
		panels.GPUNamespaceUsagePanel(datasource),
		panels.GPUNamespaceRequestPanel(datasource),
		panels.GPUNamespaceRecommendationPanel(datasource),
		panels.GPUNamespacePowerPanel(datasource),
		panels.GPUTopNamespacesPanel(datasource),
		panels.GPUNamespaceTablePanel(datasource),
	)
}

func withGPUWorkloadSection(datasource string) dashboard.Option {
	return acmHelpers.AddCustomPanelGroup("Workloads",
		gpuSectionGrid(),
		panels.GPUWorkloadDevicesPanel(datasource),
		panels.GPUWorkloadUsagePanel(datasource),
		panels.GPUWorkloadRequestPanel(datasource),
		panels.GPUWorkloadRecommendationPanel(datasource),
		panels.GPUWorkloadPowerPanel(datasource),
		panels.GPUTopWorkloadsPanel(datasource),
		panels.GPUWorkloadTablePanel(datasource),
	)
}

func withGPUVMSection(datasource string) dashboard.Option {
	return acmHelpers.AddCustomPanelGroup("Virtual Machines",
		gpuSectionGrid(),
		panels.GPUVMDevicesPanel(datasource),
		panels.GPUVMUsagePanel(datasource),
		panels.GPUVMRequestPanel(datasource),
		panels.GPUVMRecommendationPanel(datasource),
		panels.GPUVMPowerPanel(datasource),
		panels.GPUTopVMsPanel(datasource),
		panels.GPUVMTablePanel(datasource),
	)
}

// BuildGPUUtilization creates the GPU right-sizing dashboard. It is registered
// on the hub only when GPU right-sizing is enabled.
func BuildGPUUtilization(project string, datasource string, clusterLabelName string) (dashboard.Builder, error) {
	return dashboard.New("acm-rs-gpu-utilization",
		dashboard.ProjectName(project),
		dashboard.Name("ACM Right-Sizing GPU"),
		dashboard.Duration(time.Hour*24*7),

		dashboard.AddVariable("cluster",
			listVar.List(
				labelValuesVar.PrometheusLabelValues("cluster",
					dashboards.AddVariableDatasource(datasource),
					labelValuesVar.Matchers(
						promql.SetLabelMatchers(
							"acm_rs:namespace:gpu_request",
							[]promql.LabelMatcher{},
						)),
				),
				listVar.DisplayName("Cluster"),
				listVar.DefaultValue("local-cluster"),
				listVar.AllowAllValue(false),
				listVar.AllowMultiple(false),
			),
		),

		dashboard.AddVariable("profile",
			listVar.List(
				labelValuesVar.PrometheusLabelValues("profile",
					dashboards.AddVariableDatasource(datasource),
					labelValuesVar.Matchers(
						promql.SetLabelMatchers(
							`acm_rs:namespace:gpu_usage{cluster="$cluster"}`,
							[]promql.LabelMatcher{},
						)),
				),
				listVar.DisplayName("Profile"),
				listVar.DefaultValue("Max OverAll"),
				listVar.AllowAllValue(false),
				listVar.AllowMultiple(false),
			),
		),

		dashboard.AddVariable("days",
			listVar.List(
				staticListVar.StaticList(
					staticListVar.Values("1d", "2d", "5d", "10d", "30d", "60d", "90d"),
				),
				listVar.DisplayName("Days"),
				listVar.DefaultValue("10d"),
				listVar.AllowAllValue(false),
				listVar.AllowMultiple(false),
			),
		),

		dashboard.AddVariable("namespace",
			listVar.List(
				labelValuesVar.PrometheusLabelValues("namespace",
					dashboards.AddVariableDatasource(datasource),
					labelValuesVar.Matchers(
						promql.SetLabelMatchers(
							`{__name__=~"acm_rs:namespace:gpu_request|acm_rs:vm:gpu_request",cluster="$cluster",profile="$profile"}`,
							[]promql.LabelMatcher{},
						)),
				),
				listVar.DisplayName("Namespace"),
				listVar.DefaultValue("$__all"),
				listVar.AllowAllValue(true),
				listVar.AllowMultiple(true),
			),
		),

		withGPUNamespaceSection(datasource),
		withGPUWorkloadSection(datasource),
		withGPUVMSection(datasource),
	)
}
