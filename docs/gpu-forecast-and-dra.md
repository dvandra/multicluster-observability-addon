# GPU weekday forecast and DRA requests

Status: plan. This is the spec for the forecast dashboards and for comparing a GPU recommendation with a GPU request. It is not all current behavior. The forecast dashboards are on `feature/forecast-01`. The GPU utilization dashboard on `feature/gpu-rightsizing` shows devices in use, utilization, request, recommendation, model, and virtual machines.

Date: 2026-12-17

## What the forecast is for

The daily recommendation is one number for the whole window: a profile of the last day, times the recommendation percentage (110 by default). That number is dominated by the busiest sample. A Monday batch and a quiet Sunday produce the same request.

The weekday forecast asks a narrower question. What did this cluster, namespace, workload, or virtual machine need on this same weekday, and what request covers that day with a small buffer? The History variable picks how many previous copies of that weekday are included: 7, 14, 30, 60, or 90 days. Only every 7th day is a sample, so 30 days is the last four copies of that weekday.

## The three profiles

Every GPU, CPU, and memory series is recorded three ways. Each 5-minute sample is already a peak of that interval. The daily rule then reduces those peaks.

| Profile | Daily aggregation | What it keeps | Use it for |
| --- | --- | --- | --- |
| Max OverAll | `max_over_time` over 1d | The highest peak of the day | GPU device count, memory, and any request that must survive the worst sample |
| P99 | `quantile_over_time(0.99)` over 1d | The day with the top 1% of peaks removed | A tighter CPU or utilization request when a single sample is noise |
| P95 | `quantile_over_time(0.95)` over 1d | The day with the top 5% of peaks removed | CPU, and GPU utilization, where a short kernel should not size the whole weekday |

The forecast reads one of those daily series. It does not blend the three profiles into one value. The profile selector on the utilization dashboard remains the way to compare Max, P99, and P95 for the current recommendation. The forecast dashboards pin the profile that matches the resource.

- CPU and GPU utilization use P95. A short burst is visible on the utilization chart and does not become the request.
- Memory and GPU device count use Max OverAll. Memory that was needed once in the day still has to be reserved. A GPU is a whole device: the count for that weekday is the busiest sample, not a percentile of a percent.

P99 stays available for the same series. It is the step between P95 and the max when a workload's spikes are real but rare. Percentile profiles are comparable only across clusters that used the same evaluation interval, because each 5-minute sample is the peak of that interval and a coarser interval changes which peaks P95 and P99 see. Max OverAll does not move when the interval changes.

## How one forecast number is built

1. Read the daily profile for the selected cluster, namespace, and resource.
2. For each same weekday still inside History (7d, 14d, 21d, up to 84d), take `last_over_time(series[1d] offset Nd)`. The 1d range finds the daily sample. A bare `series offset 7d` only looks back five minutes, so a series written once a day is usually empty.
3. Drop an offset when History is shorter than that many days.
4. Take the median of the samples that remain (`quantile 0.5`). One holiday or one incident does not set the request.
5. If last week is above that median, use last week. A workload that just grew is not hidden by older quiet weeks.
6. Add 10% headroom. That is the same 110 recommendation percentage the other right-sizing rules use.
7. Cap the result at 25% above the median. One spike can raise the request, and it cannot raise it without a limit. Usage at 80% of this forecast is the bottom of the green band, because 1 / 1.25 = 0.80.

The stat band is current usage divided by that forecast.

- Below 80%: this weekday is using less than the forecast reserved. The request is a candidate to shrink.
- 80% to 100%: the request matches this weekday.
- Above 100%: this weekday is past the forecast. The request is a candidate to grow.

## Why this is a tighter result

Max OverAll times 110% reserves the worst sample in the window for every day of the week. The weekday median of P95 (CPU and GPU utilization) or of Max (devices and memory) follows the week. Monday can stay large while Sunday can shrink. The median removes a single odd week, the comparison with last week keeps a real ramp, and the 25% cap stops that ramp from becoming the new maximum.

GPU utilization and GPU devices are different numbers. DCGM reports each device as 0–100. Devices in use are that sum divided by 100, so four devices at 50% are 2.00 devices. The device forecast is the number to compare with the allocation. The utilization forecast, from P95, shows whether those devices were actually busy or only reserved. The panel an operator acts on is the device count.

## DRA: recommended devices against requested devices

The request series today is `kube_pod_container_resource_requests` for `nvidia.com/gpu` and `amd.com/gpu`. A Dynamic Resource Allocation GPU does not have to appear on that metric. The pod holds a ResourceClaim, and the allocated devices are on the claim status for drivers `gpu.nvidia.com` and `gpu.amd.com`.

Adding the two counts is the wrong request. The same device is often visible both as an extended resource and as a claim, and the sum then says the pod asked for two GPUs. The recommendation looks too small next to that inflated request, or a later shrink recommendation removes a device the workload is still using.

The request for one pod is one of these, not the sum:

- The number of allocated devices on the GPU claim, when that pod has a claim for `gpu.nvidia.com` or `gpu.amd.com`.
- Otherwise the extended-resource request.

`or` with the claim side first keeps a classic request when no claim exists, uses the claim when that is the only allocation, and does not add the two when both exist. Pods join to the claim through `kube_pod_resourceclaim_info`. Claims for other drivers, such as NICs, stay out of the GPU count.

The recommendation is not a forecast of that request. It is the weekday forecast of devices in use: DCGM utilization summed and divided by 100, then the median, headroom, and cap above. The two numbers on the panel are:

- Requested: the DRA-or-extended count.
- Recommended: the weekday device forecast.

Requested minus recommended is the gap. A positive gap is capacity reserved beyond this weekday. A negative gap is a weekday whose devices in use exceed the allocation. Utilization stays a percent beside those counts. It explains the recommendation. It is not the recommendation.

Virtual machines use the same comparison. The virt-launcher pod carries `vm.kubevirt.io/name`. Its claim or its extended-resource request is the VM request, and DCGM series on that pod are the VM's devices in use.

## The forecast stat error

A forecast stat that shows

```text
{"status":"error","error":"1:49: parse error: offset modifier must be preceded by an instant vector selector or range vector selector or a subquery"}
```

is the same-weekday query with `offset` attached to `sum(...)`. Column 49 is the `sum` inside `label_replace(sum(...))`. Prometheus accepts `offset` on a selector, a range selector, or a subquery. `sum(series) offset 7d` and `(sum(series)) offset 7d` are neither of those, so the panel prints the parse error instead of a number.

The query that parses, and that still finds a once-a-day sample, is:

```promql
sum(last_over_time(series[1d] offset 7d))
```

The offset belongs to `[1d]`. The sum stays around that result. That is the form the forecast stats and tables use.
