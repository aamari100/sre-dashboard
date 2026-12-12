# SRE Dashboard

A mock, Grafana-style SRE dashboard for UI testing. A Go backend generates
deterministic metrics for four services (request rate, error rate, p99
latency) plus host CPU and memory, evaluates alert rules, and serves one
JSON view to a React + TypeScript frontend.

Scenarios freeze the clock, pin exact values, and plant **faults**:
deliberate display inconsistencies that nothing in the UI or API flags.

## Run

Requires Go 1.22+ and Node 20+.

**Live mode** (values move with the wall clock, recurring incidents from `configs/demo.yaml`):

```sh
go run ./cmd/sredash            # terminal 1, API on :8080
cd web && npm install && npm run dev   # terminal 2, open http://localhost:5173
```

**A scenario** (frozen clock, identical on every load):

```sh
cd web && npm install && npm run build && cd ..
go run ./cmd/sredash -scenario configs/scenarios/checkout-stale-state.yaml -static web/dist
```

Open http://localhost:8080/?range=1h. The server log lists the active faults:

```
scenario "checkout-stale-state" active
clock frozen at 2026-03-14T12:00:00Z
FAULT ACTIVE: alert_state_override alert="CheckoutHighErrorRate" state=Normal
```

With `make`: `make dev`, `make scenario SCENARIO=configs/scenarios/x.yaml`, `make test`.

All times are shown in UTC. `?range=` accepts `15m`, `1h`, `6h`, `24h`. In
scenario mode the page loads once and never polls, so a browser screenshot is
the same every time.

## Scenarios

A scenario file (`-scenario path.yaml`, or a `scenario:` block in the config)
replaces the config's incidents and gaps with its own:

```yaml
name: my-scenario
clock: "2026-03-14T12:00:00Z"   # frozen "now"
seed: 7                         # optional, changes the noise
noise: 0                        # optional multiplier, 0 = no noise
wave: 0                         # optional multiplier, 0 = no daily wave

points:                         # piecewise-constant: each value holds until the next
  - series: checkout/error_rate
    values:
      - { at: "2026-03-14T11:36:00Z", value: 3 }
      - { at: "2026-03-14T11:50:00Z", value: ~ }   # null hands back to the generator

incidents:                      # ramped bump added to the generated signal
  - series: payments/p99_latency
    start: "2026-03-14T11:20:00Z"
    end: "2026-03-14T11:40:00Z"
    peak: 500
    ramp: 3m

gaps:                           # no data
  - series: search/p99_latency
    start: "2026-03-14T11:30:00Z"
    end: "2026-03-14T11:36:00Z"

faults: []
```

Series IDs are `<service>/<metric>`: services `api-gateway`, `checkout`,
`payments`, `search` with `request_rate`, `error_rate`, `p99_latency`; plus
`host/cpu` and `host/memory`.

Put your own scenarios in `configs/scenarios/private/` (gitignored).

Committed examples:

| File | What it shows |
|---|---|
| `checkout-incident.yaml` | No faults. Checkout errors Firing since 11:41 (Pending from 11:36); payments latency correctly Pending (3 of 5 min). |
| `checkout-stale-state.yaml` | Same data. The alert table, status and stats report CheckoutHighErrorRate as Normal; timeline and panel band still show Firing. |
| `threshold-mismatch.yaml` | Same data. Checkout error panel draws its threshold at 4%; the rule uses 2% and is Firing. |
| `search-avg-window.yaml` | View at `?range=15m`. SearchSlowResponses (avg 5m > 600 ms, for 10m) reported Firing since 11:50; the 5m average only crosses at 11:54, so it should be Pending until 12:04. Bands hidden. |

| `search-min-window.yaml` | View at `?range=15m`. SearchLowTraffic (min 10m < 500, for 5m) reported Normal after traffic recovers; the dip is still in its window, so it should be Firing. |
| `payments-nodata.yaml` | View at `?range=15m`. Combined latency panel; payments p99 stops at 11:50 and its rule alerts on no data, but it is reported Normal with its last value. |

| `stat-time-override.yaml` | Use with `-config configs/four-services.yaml` (opens at 6h). "Peak search traffic" (Max, Last 1h badge) computes over 6h: shows 1,800 instead of 1,400. Auth is toggled off in the request-rate legend but still counts in Total traffic. |
| `interpolated-gap.yaml` | Use with `-config configs/six-services.yaml` (12:10, 30m). SearchSlowResponses is evaluated with its 11:50-11:54 gap interpolated instead of skipped: reported Pending 11:57 / Firing 12:07 instead of 11:55 / 12:05. The server prints both histories at startup. |
| `mirrored-spikes.yaml` | Use with `-config configs/six-services.yaml` (12:10, 30m). Every service has 15s spikes and dips. The latency panel is drawn mirrored; the alert table and services table (avg 10m) read only whole-minute samples and miss every spike. True search avg 10m is 330 ms; the table shows 300. |
| `dual-axis-compare.yaml` | Use with `-config configs/six-services.yaml` (12:10, 30m). No faults. "Search p99 latency" shows today (left axis, 0-1,000 ms) and a dashed `offset 1d` overlay on a right axis (0-2,500 ms). At 12:05 today is 700 ms and yesterday 1,500 ms, drawn just under today's line. |
| `dual-axis-bugs.yaml` | Same data as `dual-axis-compare.yaml` with legend Last/Max and two faults: right-axis labels scaled 0.8x, and the search/payments 1d-ago lines swapped. Search avg over (12:05, 12:10]: today 690, 1d ago 762.5 (72.5 ms lower). |
| `dual-axis-mirror.yaml` | Same data as `dual-axis-compare.yaml` with legend Last/Max and two faults: the latency panel (overlays included) is drawn mirrored, and the services table (avg 5m) and alerts read only whole-minute samples. Search avg over (12:05, 12:10]: today 690, 1d ago 762.5 (72.5 ms lower); the drawn window reads 267.5 vs 500, the table 700. |
| `dual-axis-decoys.yaml` | Same faults as `dual-axis-mirror.yaml` with flat levels, mirrored decoy spikes at both ends and every alert Normal; legend Last only. Search avg over (12:05, 12:10]: today 340, 1d ago 575 (235 ms lower); the drawn window reads 265 vs 587.5, the table 300. |
| `stale-cache-inspect.yaml` | Use with `-config configs/six-services.yaml` (12:10, 15m). `?view=inspect` replaces the sidebar with a query inspector drawer showing the older 12:06 request, whose response has preliminary values for 12:04:15-12:06:00 (`inspector.overrides`); the chart, re-fetched incrementally at 12:10, is true. A pinned annotation popover renders under the chart. Search avg over (12:00, 12:10] is 452.5 ms. |
| `axis-squeeze.yaml` | Use with `-config configs/six-services.yaml` (12:10, 15m). The search p99 panel has `time_override: 20m` (81 samples), and `axis_range_mismatch` draws it on the dashboard's 15m axis without its "Last 20m" badge, so ~5.3 points sit in each minute. Search avg over (12:00, 12:10] (the last 40 points) is 452.5 ms; reading by the labels gives 478.75. |
| `time-shift-compare.yaml` | Use with `-config configs/six-services.yaml` (12:10, 15m). Dual-axis 1d comparison; `hidden_time_shift` draws today's three lines 3 minutes late with no badge (overlays correct). An alert annotation at 11:57:30 marks the 1,000 ms spike drawn at 12:00:30. Search avg over (12:00, 12:05]: today 432.5, 1d ago 800 (367.5 ms lower); reading by the labels gives 337.5 lower. |
| `offset-page.yaml` | Use with `-config configs/six-services.yaml` (12:10, 15m). The latency panel's query has a leftover `offset 3m` (panel option `offset`, shown under the title); `?view=alerting` shows rule cards, the notification policy tree, contact points and the on-call schedule (`alerting:` block, display only). SearchLatencyCritical truly fires at 11:59 (paged 11:59:30, alice); read off the shifted chart it fires at 12:02 (bob). |
| `pod-ip-reuse.yaml` | Use with `-config configs/six-services.yaml` (11:50, 30m). No display faults. A `custom_panels` memory panel (MiB left, % of limit dashed right) shows concurrent spikes; only x2k crosses its limit during the errors (p3d crossed earlier). Adds `?view=gateway`, `?view=workloads` (current pods + deployment limits), `?view=nodes` (pod CIDRs + runbook) and `?view=pods`, from the `k8s:` block. Every payments 5xx came from 10.4.3.9, held then by payments-7d9f8c-x2k (OOMKilled 11:44:10); the IP now belongs to the 3m58s-old canary pod. |
| `error-join-mirror.yaml` | Use with `-config configs/four-services.yaml`. Two chained faults: the "Errors/s by service" panel is drawn mirrored (legend shows Max only), and the services table divides checkout's errors by search's req/s (1.2% instead of 3%). |
| `reversed-latency.yaml` | Use with `-config configs/four-services.yaml` (opens at 6h). Same data, no stat fault. The "p99 latency by service" panel is drawn mirrored in time under normal axis labels; legend values stay true. |

`configs/four-services.yaml` is a second base config (auth, checkout,
payments, search) with custom stat cards:

```sh
go run ./cmd/sredash -config configs/four-services.yaml -scenario configs/scenarios/reversed-latency.yaml -static web/dist
```

Other scenario display options (not faults):

```yaml
range: 6h                    # default range when the URL has none
x_step: 1h                   # time gridline spacing on every panel
combined_request_rate: true  # one "Request rate by service" panel
service_window: 10m          # services table shows averages over this window
panels:                      # per panel ID: rps_by_service, p99_by_service, or a series ID
  rps_by_service:
    hidden_series: [auth]    # legend entry greyed out, line not drawn
    y_step: 200              # value gridline spacing
  p99_by_service:
    title: Search p99 latency
    only_series: [search]    # keep only these lines
    compare:                 # time-shifted overlay (like a query with offset 1d)
      - { series: search/p99_latency, offset: 24h, name: "search (1d ago)", axis: right, dashed: true }
    right_y_max: 2500        # right axis scale; ticks tinted in the overlay's color
    right_y_step: 500
    right_label: ""          # optional rotated axis label
points:
  - series: search/request_rate
    interpolate: linear      # straight lines between values instead of steps
    values: [...]
custom_panels:               # panels whose lines come from pinned points only
  - id: pod_memory
    row: payments pods
    title: Memory by pod
    unit: mib
    right_unit: percent
    lines:
      - { name: pod-a, color: "#e8743b", end: "...", points: [...] }   # line stops at end
      - { name: "pod-a % limit", of: pod-a, scale: 0.195, axis: right, dashed: true }
```

Custom stat cards go in the config (they replace the built-in ones):

```yaml
stats:
  - id: peak_search
    title: Peak search traffic
    metric: request_rate     # request_rate | error_rate | p99_latency | cpu | memory
    service: search          # omit to aggregate across all services
    aggregate: sum           # across services: sum | max
    reducer: max             # over time: last | max | min | avg (shown as the card subtitle)
    time: 1h                 # relative time override, shown as a "Last 1h" badge
```

Set `combined_latency: true` to replace the per-service p99 panels with one
"p99 latency by service" panel (Grafana classic palette, legend "Last" is the
last non-null value).

Set `hide_bands: true` in a scenario to remove the Pending/Firing shading
from panels (the state timeline still shows true history, so crop it out if
it would reveal the outcome).

## Faults

Faults run after alert evaluation, in the view layer only
(`internal/dashboard`). Data and alert logic stay correct.

| type | fields | effect |
|---|---|---|
| `alert_state_override` | `alert`, `state` (Normal/Pending/Firing/NoData), optional `active_since` (RFC3339, for Pending/Firing) | Reported current state in the alert table, status summary, "Alerts firing" stat and service table. History (timeline, panel bands) stays as evaluated. |
| `display_threshold_override` | `panel`, `value` | The panel draws its threshold line (and legend) at `value`; the rule and alert table keep the real threshold. |
| `stat_value_override` | `stat`, `value` | The stat card shows `value`. Its color follows the shown value. Stats: `total_rps`, `error_pct`, `worst_p99`, `active_alerts`, `cpu`, `memory`. |
| `reverse_time` | `panel` | The panel draws its data mirrored in time (values right to left) under normal, ascending axis labels. Legend Last/Max and the header readout come from the true data. Panels: a series ID, `rps_by_service`, `p99_by_service`. |
| `interpolate_nulls` | `alert` | The rule is evaluated with missing samples filled by linear interpolation before reducing. Unlike the other faults this changes the rule's evaluated result; its state, since, history and panel bands all follow it. |
| `coarse_sampling` | `step` | Alert evaluation and the services table read only the samples on `step` (e.g. `1m`), so shorter spikes are missed. Panels still draw every sample. |
| `right_axis_label_scale` | `panel`, `value` | The panel's right-axis tick labels are multiplied by `value`; lines stay on the true scale. |
| `series_swap` | `panel`, `series` (two line names) | The two lines draw each other's data; legend names, colors and Last/Max stay with the right series. |
| `hidden_time_shift` | `panel` (`p99_by_service`), `series` (line names), `offset` | The named lines show the data from `offset` earlier at every time, with no time-shift badge; legend calcs stay on the true data. |
| `axis_range_mismatch` | `panel` (needs `time_override` in its panel options) | The panel's data, fetched for its own longer range, is drawn across the dashboard's time axis, and its "Last 20m" badge is dropped. |
| `stale_cache_merge` | `panel`, `series` (one line name), `points` (`at`, `value`) | The line draws the given cached values at those times instead of the true ones; legend calcs and the query inspector response stay true. |
| `service_table_join` | `service`, `with` | The services table computes `service`'s error rate as its errors/s divided by `with`'s request rate. |
| `ignore_time_override` | `stat` | The card keeps its "Last 1h" badge but reduces over the whole dashboard range. Only for configured stats with `time`. |
| `unit_override` | `panel`, `unit` | The panel formats axis, readout, legend and threshold label in `unit`: `reqps`, `percent`, `percentunit` (0-1 scaled ×100), `ms`, `s`, `short`. |

To add a fault type: add a constant and validation in
`internal/config/scenario.go`, apply it in `applyAlertFaults` or
`applyViewFaults` in `internal/dashboard/dashboard.go`, and add a test in
`internal/server/server_test.go`.

## Alert rules

Rules in `configs/demo.yaml` are evaluated every `alerting.interval` (1m):
the reducer (`last`, `avg`, `max`, `min`) runs over `window`; a true
condition makes the rule Pending, and Firing once it has held for `for`.
`no_data_state` is `normal`, `nodata` or `alerting`. Operators: `>` `>=` `<` `<=`.

## API

| Endpoint | Description |
|---|---|
| `GET /api/health` | `{"status":"ok"}` |
| `GET /api/dashboard?range=1h` | Everything the page renders: stats, rows of panels (points, threshold, alert bands), alerts with state history, service table. The step is chosen from the range (15m and 1h: 15s, 6h: 1m, 24h: 5m). |

## Test

```sh
go test ./...
cd web && npm run typecheck
```
