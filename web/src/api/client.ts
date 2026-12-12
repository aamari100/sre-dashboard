export type AlertState = "Normal" | "Pending" | "Firing" | "NoData";

export interface Point {
  t: number; // unix ms
  v: number | null;
}

export interface Span {
  from: number;
  to: number;
  state: AlertState;
}

export interface Stat {
  id: string;
  title: string;
  value: number | null;
  unit: string;
  status: "ok" | "warning" | "critical" | "neutral" | "nodata";
  subtitle?: string;
  reducer: "last" | "max" | "min" | "avg";
  timeOverride?: string; // e.g. "1h"
}

// Calcs are legend values computed by the server from the underlying data.
export interface Calcs {
  last: number | null;
  lastT: number;
  max: number | null;
}

export interface Panel {
  id: string; // "service/metric", or a panel name for multi-series panels
  title: string;
  unit: string;
  points?: Point[]; // single-series panels
  // multi-series panels; axis "right" uses the right value axis
  series?: { name: string; points: Point[]; hidden?: boolean; calcs: Calcs; axis?: "right"; dashed?: boolean; dash?: string }[];
  threshold: { value: number; op: string; severity: string } | null;
  bands: Span[];
  yStep?: number; // value gridline spacing
  calcs: Calcs; // single-series panels
  legendCalcs?: ("last" | "max" | "none")[]; // legend values to show; default both, ["none"] hides them
  connectNulls?: boolean; // draw lines straight across missing samples
  showPoints?: boolean; // marker at every sample
  yMax?: number; // fixed top of the value axis
  yMin?: number; // bottom of the value axis when lines go below zero
  colors?: string[]; // per-series colors, in series order
  rightYMax?: number; // right value axis
  rightYStep?: number;
  rightLabel?: string;
  rightLabelScale?: number; // multiplies right-axis tick labels
  rightUnit?: string; // unit of right-axis lines; default unit
  annotation?: Annotation; // pinned-open annotation popover
  timeOverride?: string; // panel's own relative range, shown as a badge
  from?: number; // start of the panel's time axis; default the dashboard's
  query?: string; // query text shown under the title
  stack?: boolean; // series stacked in order, filled between
  pinTooltip?: number; // crosshair tooltip pinned open at this time (unix ms)
}

export interface PolicyNode {
  matchers: string[] | null;
  receiver: string;
  continue: boolean;
  groupWait: string;
  groupBy: string[] | null;
  children: PolicyNode[] | null;
}

export interface Shift {
  who: string;
  from: string; // RFC3339
  to: string;
  note?: string;
}

// The alerting page (?view=alerting): display config only.
export interface AlertingPage {
  folder?: string; // rules header; default "folder search · group latency"
  rules: { name: string; expr: string; for: string; interval: string; labels: Record<string, string>; summary: string }[];
  policy: PolicyNode;
  contactPoints: { name: string; integration: string; target: string }[];
  schedule: { name: string; from: string; to: string; layers: { name: string; shifts: Shift[] }[]; overrides: Shift[] | null };
}

export interface Annotation {
  t: number;
  boxFrom: number; // the popover covers the plot between these times
  boxTo: number;
  title: string;
  text?: string[];
  tags?: string[];
}

export interface InspectorRequest {
  started: string;
  panel: string;
  refId: string;
  query: string;
  from: number; // unix ms
  to: number;
  step: number; // seconds
  cache: string;
  status: number;
  duration: string;
  size: string;
}

export interface Inspector {
  panel: string;
  requests: InspectorRequest[];
  selected: number;
  notes?: string[];
  response: { metric: Record<string, string>; values: [number, string][] };
}

export interface Row {
  title: string;
  panels: Panel[];
}

export interface Alert {
  name: string;
  service: string;
  metric: string;
  unit: string;
  severity: "critical" | "warning";
  summary: string;
  op: string;
  threshold: number;
  for: string;
  reducer: string;
  window: string;
  expr?: string; // PromQL shown for the rule
  noData: "normal" | "nodata" | "alerting";
  state: AlertState;
  activeSince: number | null;
  value: number | null;
  lastEval: number;
  history: Span[];
}

export interface ServiceRow {
  name: string;
  cells: { metric: string; unit: string; value: number | null; state: AlertState | "" }[];
}

export interface DashboardView {
  environment: string;
  live: boolean;
  now: number;
  from: number;
  range: string;
  step: number;
  xStep?: number; // ms between time gridlines
  xLabelStep?: number; // ms between time labels; default xStep
  alertGroup?: string;
  evalInterval: string;
  stats: Stat[];
  rows: Row[];
  alerts: Alert[];
  services: ServiceRow[];
  serviceWindow?: string; // services table shows averages over this window
  inspector?: Inspector; // query inspector page (?view=inspect)
  hideAlerts?: boolean; // drop alert panels from the dashboard page
  alerting?: AlertingPage; // alerting page (?view=alerting)
  k8s?: K8sPages; // gateway, pods and workloads pages
  title?: string; // dashboard title; default "SRE Overview"
  timezone?: string; // dashboard timezone (IANA); default UTC
  timezoneHidden?: boolean; // Browser Time: no zone name shown
  variables?: { name: string; value: string }[]; // template variables bar
  hideSidebar?: boolean;
  greyscale?: boolean; // monochrome rendering
  connections?: Connections; // connection chart in place of the services sidebar
  timeline?: { name: string; service: string; history: Span[] }[]; // pinned alert state timeline
  trace?: Trace; // trace waterfall
}

export interface Trace {
  title: string;
  traceId: string;
  start: string;
  spans: { id: string; parent: string; service: string; op: string; start: number; dur: number }[];
}

export interface Connections {
  title: string;
  left: string[];
  right: string[];
  edges: { from: string; to: string }[];
  color: string;
}

export interface TimeSpan {
  from: string; // RFC3339
  to: string;
}

export interface Pod {
  name: string;
  deployment: string;
  image: string;
  ip: string;
  node: string;
  start: string;
  end: string | null; // null = still running
  reason: string;
}

export interface K8sPages {
  namespace: string;
  gateway: { title: string; rows: { ip: string; active: TimeSpan[] | null; errors: TimeSpan[] | null }[] };
  pods: Pod[];
  deployments: { name: string; ready: string; image: string; memoryRequest: string; memoryLimit: string }[] | null;
  nodes: { name: string; status: string; podCIDR: string; zone: string }[] | null;
  runbook: { title: string; path: string[] | null; notes: string[] | null };
  topology?: { title: string; at: string; edges: { from: string; to: string; label: string }[] };
}

// fetchDashboard loads the view; with no range the server's default applies.
export async function fetchDashboard(range: string | null): Promise<DashboardView> {
  const res = await fetch(range ? `/api/dashboard?range=${encodeURIComponent(range)}` : "/api/dashboard");
  if (!res.ok) {
    const body = await res.json().catch(() => null);
    throw new Error(body?.error ?? `${res.status} ${res.statusText}`);
  }
  return res.json();
}
