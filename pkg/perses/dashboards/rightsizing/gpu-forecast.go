// Copyright (c) Red Hat, Inc.
// Copyright Contributors to the Open Cluster Management project
// Licensed under the Apache License 2.0

package rightsizing

import (
	"time"

	"github.com/perses/community-mixins/pkg/dashboards"
	commonSdk "github.com/perses/perses/go-sdk/common"
	"github.com/perses/perses/go-sdk/dashboard"
	tablePanel "github.com/perses/plugins/table/sdk/go"
	acmHelpers "github.com/stolostron/multicluster-observability-addon/pkg/perses/dashboards/acm"
	panels "github.com/stolostron/multicluster-observability-addon/pkg/perses/panels/rightsizing"
)

const (
	gpuDeviceUsageDescription    = "GPU devices in use. DRA allocations for NVIDIA and AMD drivers are added to nvidia.com/gpu and amd.com/gpu requests."
	gpuDeviceForecastDescription = "GPU devices for this weekday. DRA allocations and extended-resource requests are combined, then given 10% headroom and capped at 25%."
	gpuUtilUsageDescription      = "Today's GPU utilization for the current selection."
	gpuUtilForecastDescription   = "GPU utilization for this weekday, plus 10% headroom and capped at 25%."
)

// BuildGPUForecast creates the GPU device and utilization weekday-forecast dashboard.
func BuildGPUForecast(project string, datasource string, _ string) (dashboard.Builder, error) {
	match := `cluster="$cluster",namespace=~"$namespace"`
	devices := forecastTotal(forecastSelector("acm_rs:namespace:gpu_request", match, panels.MemoryForecastProfile))
	util := forecastTotal(forecastSelector("acm_rs:namespace:gpu_usage", match, panels.CPUForecastProfile))
	deviceTable := forecastBy(forecastSelector("acm_rs:namespace:gpu_request", match, panels.MemoryForecastProfile), "namespace")
	utilTable := forecastBy(forecastSelector("acm_rs:namespace:gpu_usage", match, panels.CPUForecastProfile), "namespace")
	return dashboard.New("acm-rs-gpu-forecast",
		dashboard.ProjectName(project),
		dashboard.Name("ACM Right-Sizing GPU Forecast"),
		dashboard.Duration(time.Hour*24*30),
		forecastClusterVar(datasource, "acm_rs:namespace:gpu_request"),
		forecastHistoryVar(),
		forecastNamespaceVar(datasource, `acm_rs:namespace:gpu_request{cluster="$cluster",profile="Max OverAll"}`),
		gpuForecastTable(datasource, deviceTable, utilTable),
		forecastSection(datasource, "GPU devices", devices, dashboards.DecimalUnit, 2, gpuDeviceUsageDescription, gpuDeviceForecastDescription),
		forecastSection(datasource, "GPU utilization", util, dashboards.PercentUnit, 1, gpuUtilUsageDescription, gpuUtilForecastDescription),
	)
}

// gpuForecastTable adds one row per namespace for device count and utilization forecasts.
func gpuForecastTable(datasource, deviceSelector, utilSelector string) dashboard.Option {
	deviceBand := nsForecastCol("value #3", "Devices vs forecast", forecastBandDescription, &commonSdk.Format{Unit: &dashboards.PercentDecimalUnit, DecimalPlaces: 1}, panels.ForecastBandCellSettings())
	deviceBand.Sort = tablePanel.DescSort
	cols := []panels.ColumnSettingsWithLink{
		nsForecastCol("namespace", "Namespace", "Namespace in the selected cluster", nil, nil),
		nsForecastCol("value #1", "GPU devices", gpuDeviceUsageDescription, &commonSdk.Format{Unit: &dashboards.DecimalUnit, DecimalPlaces: 2}, nil),
		nsForecastCol("value #2", "Device forecast", gpuDeviceForecastDescription, &commonSdk.Format{Unit: &dashboards.DecimalUnit, DecimalPlaces: 2}, nil),
		deviceBand,
		nsForecastCol("value #4", "GPU utilization", gpuUtilUsageDescription, &commonSdk.Format{Unit: &dashboards.PercentUnit, DecimalPlaces: 1}, nil),
		nsForecastCol("value #5", "Utilization forecast", gpuUtilForecastDescription, &commonSdk.Format{Unit: &dashboards.PercentUnit, DecimalPlaces: 1}, nil),
		nsForecastCol("value #6", "Utilization vs forecast", forecastBandDescription, &commonSdk.Format{Unit: &dashboards.PercentDecimalUnit, DecimalPlaces: 1}, panels.ForecastBandCellSettings()),
	}
	return acmHelpers.AddCustomPanelGroup("Namespaces",
		[]acmHelpers.GridItem{{X: 0, Y: 0, W: 24, H: 12}},
		panels.ForecastEntityTable(datasource, "GPU forecast", forecastTableDescription, cols, []string{"namespace"},
			deviceSelector,
			panels.WeekdayForecastRequest(deviceSelector),
			panels.ForecastBandQuery(deviceSelector),
			utilSelector,
			panels.WeekdayForecastRequest(utilSelector),
			panels.ForecastBandQuery(utilSelector),
		),
	)
}
