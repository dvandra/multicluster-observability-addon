# GPU right-sizing

Status: current behavior on `feature/gpu-rightsizing`, plus the DRA comparison that is still a plan. Weekday forecasting for GPU is a separate dashboard on `feature/forecast-01` and is described in `docs/weekday-forecast.md`.

Date: 2026-12-17

## What is on the hub

GPU right-sizing is on when its analytics key is omitted. An explicit `enabled: false` stays off. It does not follow the namespace right-sizing switch.

The hub dashboard is `acm-rs-gpu-utilization`, displayed as **ACM Right-Sizing GPU**. It is registered when GPU right-sizing is enabled. Three sections use the same layout: five stats, a devices-in-use chart, then a table.

- GPU, grouped by namespace
- Workloads
- Virtual machines

Spoke rules record the series. The daily profiles are federated to the hub. The `:5m` series stay on the spoke.

## What each number means

DCGM reports each device as a percent from 0 to 100. Four GPUs at 50% are a sum of 200, which is 2.00 devices in use. The dashboard divides that sum by 100 wherever it shows a device count.

| Panel | Series | What it shows |
| --- | --- | --- |
| GPU Usage | `gpu_usage / 100` | Devices in use |
| GPU Utilization | `(gpu_usage / gpu_request) / 100` | Average percent across the requested devices |
| GPU Request | `gpu_request` | Devices requested |
| GPU Recommendation | `gpu_recommendation / 100` | Recommended devices. The rule is usage times the recommendation percentage (110 by default), then the panel divides by 100 |
| GPU Power (W) | `gpu_power_usage_watts` | Watts. This Perses version has no watt unit, so the title and the column carry `(W)` |

The chart is the top 20 series by devices in use, with a decimal axis.

The table adds **GPU Type** from the DCGM `modelName` label, for example A100 or H100. Usage and utilization are per model. Request, recommendation, memory, and power are the namespace, workload, or VM total, repeated on each model row. If DCGM has no `modelName`, the per-type rows are empty and the stat row still shows the totals.

Profiles on this dashboard are the usual three: Max OverAll, P99, and P95. The selector compares them. It does not build the weekday forecast. That forecast pins P95 for utilization and Max OverAll for the device count, as written in `docs/weekday-forecast.md`.

## Where the series come from

Requests for pods and workloads are `kube_pod_container_resource_requests` for `nvidia.com/gpu` and `amd.com/gpu`. Usage, power, memory, and model come from DCGM: `accelerator_gpu_utilization`, `accelerator_power_usage_watts`, and `accelerator_memory_used_bytes`. The pod and workload rules keep Running pods and join the existing pod-to-workload mapping.

Virtual machines are in the same PrometheusRule, under the same GPU switch.

- Usage, power, memory, and model are DCGM series on the virt-launcher pod, joined through `kube_pod_labels` and `label_vm_kubevirt_io_name`.
- The request prefers that pod's extended-resource request. `kubevirt_vm_resource_requests` is used only when the launcher series is absent, so the two are not added.
- The namespace variable includes namespaces that only have VM GPU series.

## DRA, still to build

A Dynamic Resource Allocation GPU does not have to appear on `kube_pod_container_resource_requests`. The pod holds a ResourceClaim, and the allocated devices are on the claim status for drivers `gpu.nvidia.com` and `gpu.amd.com`.

Adding the claim count to the extended-resource count is the wrong request. The same device is often visible as both, and the sum says the pod asked for two GPUs. The recommendation then looks too small, or a later shrink removes a device the workload is still using.

The request for one pod should be one of these:

- The number of allocated devices on the GPU claim, when that pod has a claim for `gpu.nvidia.com` or `gpu.amd.com`.
- Otherwise the extended-resource request.

`or`, with the claim side first. A pod with only a classic request keeps that request. A pod with only a claim uses the claim. A pod with both keeps the claim and does not add the extended resource again. Claims for other drivers, such as NICs, stay out of the GPU count. Pods join to the claim through `kube_pod_resourceclaim_info`.

The recommendation stays devices in use: DCGM utilization summed and divided by 100, then the profile and the 110 percent headroom. On the forecast dashboard it is the weekday forecast of that device count, not a forecast of the request. Requested minus recommended is the gap. Utilization stays a percent beside those counts. It explains the recommendation. It is not the recommendation.

Virtual machines use the same comparison. The virt-launcher pod already carries the VM name, so its claim or its extended-resource request is the VM request, and DCGM on that pod is the VM's devices in use.

This DRA choice is not in the rules on `feature/gpu-rightsizing` yet. The shipped request is the extended resource, with the VM fallback described above.
