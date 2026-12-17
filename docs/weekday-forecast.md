# Weekday forecast

Status: plan, with the query fix already on `feature/forecast-01`. The dashboards are not on `feature/gpu-rightsizing`.

Date: 2026-12-17

## What it answers

The daily recommendation is one number for the whole window: a profile of the last day, times the recommendation percentage (110 by default). The busiest sample sets the request for every day. A Monday batch and a quiet Sunday then look the same.

The weekday forecast asks a narrower question. What did this cluster, namespace, workload, or virtual machine need on this same weekday, and what request covers that day with a small buffer?

The History variable chooses how far back to look: 7, 14, 30, 60, or 90 days. Only every 7th day is a sample, so 30 days is the last four copies of that weekday.

Dashboards on `feature/forecast-01`:

| Dashboard | What it forecasts |
| --- | --- |
| ACM Right-Sizing Cluster Forecast | Cluster CPU and memory |
| ACM Right-Sizing Namespace Forecast | Namespace CPU and memory, plus one row per namespace |
| ACM Right-Sizing VM Forecast | Virtual machine CPU and memory |
| ACM Right-Sizing GPU Forecast | GPU devices and GPU utilization, plus one row per namespace |

## Which profile, and why the result is tighter

Every CPU, memory, and GPU series is recorded three ways. Each 5-minute sample is already the peak of that interval. The daily rule then reduces those peaks.

| Profile | Daily aggregation | What it keeps |
| --- | --- | --- |
| Max OverAll | `max_over_time` over 1d | The highest peak of the day |
| P99 | `quantile_over_time(0.99)` over 1d | The day with the top 1% of peaks removed |
| P95 | `quantile_over_time(0.95)` over 1d | The day with the top 5% of peaks removed |

The forecast reads one of those daily series. It does not blend the three profiles into one value.

- CPU and GPU utilization use **P95**. A short spike stays visible on the chart and does not size the weekday.
- Memory and GPU device count use **Max OverAll**. Memory that was needed once still has to be reserved. A GPU is a whole device, so the weekday count is the busiest sample, not a percentile of a percent.
- P99 stays on the same series for the case between those two: spikes that are real but rare.

Percentile profiles are comparable only across clusters that used the same evaluation interval. Each 5-minute sample is the peak of that interval, so a coarser interval changes which peaks P95 and P99 see. Max OverAll does not move when the interval changes.

Max OverAll times 110% reserves the worst sample for every day of the week. The weekday median follows the week, so Monday can stay large while Sunday can shrink.

## How one forecast number is built

1. Read the daily profile for the selected cluster, namespace, and resource.
2. For each same weekday still inside History (7d, 14d, 21d, up to 84d), take `last_over_time(series[1d] offset Nd)`.
3. Drop an offset when History is shorter than that many days.
4. Take the median of the samples that remain (`quantile 0.5`). One holiday or one incident does not set the request.
5. If last week is above that median, use last week. A workload that just grew is not hidden by older quiet weeks.
6. Add 10% headroom. That is the same 110 recommendation percentage the other right-sizing rules use.
7. Cap the result at 25% above the median. One spike can raise the request, and it cannot raise it without a limit.

The stat band is current usage divided by that forecast.

- Below 80%: this weekday is using less than the forecast reserved. The request is a candidate to shrink. 80% is the floor because `1 / 1.25 = 0.80`.
- 80% to 100%: the request matches this weekday.
- Above 100%: this weekday is past the forecast. The request is a candidate to grow.

## The stat panel parse error

A forecast stat that shows

```text
{"status":"error","error":"1:49: parse error: offset modifier must be preceded by an instant vector selector or range vector selector or a subquery"}
```

sent `offset` after `sum(...)`. Column 49 is that `sum` inside `label_replace(sum(...))`. Prometheus accepts `offset` on a selector, a range selector, or a subquery. `sum(series) offset 7d` is none of those, so the panel prints the parse error.

A bare `series offset 7d` would parse, and it would still miss the sample. A daily series is written once a day, and a bare offset only looks back five minutes.

The query on `feature/forecast-01` (`0b6f8cf`) is:

```promql
sum(last_over_time(series[1d] offset 7d))
```

The offset belongs to `[1d]`. The sum stays around that result. Rebuild the addon image from `feature/forecast-01` for the stat panels to clear.
