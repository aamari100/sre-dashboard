package config

import (
	"fmt"
	"strings"
	"time"
)

// Scenario pins the dashboard to a reproducible state. When a scenario is
// active, only its incidents, gaps and points apply; the base config's
// incidents and gaps are ignored.
type Scenario struct {
	Name        string        `yaml:"name"`
	Description string        `yaml:"description"`
	Clock       *Time         `yaml:"clock"` // frozen "now"
	Seed        *int64        `yaml:"seed"`  // overrides metrics.seed
	Noise       *float64      `yaml:"noise"` // noise multiplier; 0 gives clean lines
	Wave        *float64      `yaml:"wave"`  // daily-wave multiplier; 0 gives flat baselines
	Incidents   []Incident    `yaml:"incidents"`
	Gaps        []Gap         `yaml:"gaps"`
	Points      []PointSeries `yaml:"points"`
	Faults      []Fault       `yaml:"faults"`
	HideBands   bool          `yaml:"hide_bands"` // don't shade Pending/Firing periods on panels
	// CombinedLatency replaces the per-service p99 panels with one
	// "p99 latency by service" panel holding every service's line.
	CombinedLatency bool `yaml:"combined_latency"`
	// CombinedRequestRate does the same for request rate.
	CombinedRequestRate bool `yaml:"combined_request_rate"`
	// CombinedErrors adds an "Errors/s by service" panel (request rate x
	// error rate).
	CombinedErrors bool `yaml:"combined_errors"`
	// HideServiceRows drops the per-service rows of single-series panels.
	HideServiceRows bool `yaml:"hide_service_rows"`
	// ServiceWindow makes the services table show each metric's average over
	// this window instead of its current value; 0 = current.
	ServiceWindow time.Duration `yaml:"service_window"`

	Range time.Duration `yaml:"range"`  // default dashboard range when the URL has none
	XStep time.Duration `yaml:"x_step"` // time gridline spacing on all panels; 0 = automatic
	// XLabelStep spaces the time labels separately from the gridlines; 0 = same as XStep.
	XLabelStep time.Duration           `yaml:"x_label_step"`
	Panels     map[string]PanelOptions `yaml:"panels"` // keyed by panel ID

	// Inspector adds a query inspector page (?view=inspect) with a request log
	// and the raw response of one request.
	Inspector *Inspector `yaml:"inspector"`
	// HideAlerts drops the alert status, alert table and state timeline from
	// the dashboard page.
	HideAlerts bool `yaml:"hide_alerts"`
	// Alerting adds an alerting page (?view=alerting): rule definitions,
	// notification policies, contact points and an on-call schedule. It is
	// display config only; nothing here is evaluated.
	Alerting *AlertingPage `yaml:"alerting"`
	// K8s adds the gateway (?view=gateway), pod lifecycle (?view=pods) and
	// workloads (?view=workloads) pages. Display config only.
	K8s *K8sPages `yaml:"k8s"`
	// CustomPanels are extra time series panels whose lines come straight
	// from pinned points (held until the next point), e.g. per-pod metrics
	// the generator doesn't model. A line can start and stop.
	CustomPanels []CustomPanel `yaml:"custom_panels"`

	// Title replaces the dashboard title ("SRE Overview").
	Title string `yaml:"title"`
	// TimeZone is the dashboard's timezone (IANA name, e.g. America/Chicago),
	// like Grafana's dashboard setting: panel axes, annotations and the header
	// show times in it. The alerting page's on-call schedule stays in UTC.
	TimeZone string `yaml:"timezone"`
	// TimeZoneBrowser treats TimeZone as the viewer's browser zone (Grafana's
	// "Browser Time"): times use it, but no zone name is shown anywhere.
	TimeZoneBrowser bool `yaml:"timezone_browser"`
	// Variables are template variables shown under the header with their
	// current values. Display only: queries quote them as $name.
	Variables []Variable `yaml:"variables"`
	// HideStats, HideHostRow and HideSidebar drop the stat cards, the host
	// row and the services sidebar from the dashboard page.
	HideStats   bool `yaml:"hide_stats"`
	HideHostRow bool `yaml:"hide_host_row"`
	HideSidebar bool `yaml:"hide_sidebar"`
	// Greyscale renders the page in monochrome, like a printed or exported
	// dashboard: lines are told apart only by their dash patterns.
	Greyscale bool `yaml:"greyscale"`
	// Connections replaces the services sidebar with a connection chart:
	// left nodes linked to right nodes by curves.
	Connections *Connections `yaml:"connections"`
	// Timeline is an alert state timeline of pinned spans, shown below the
	// panels whether or not alerts are hidden.
	Timeline []TimelineLane `yaml:"timeline"`
	// Trace is a Tempo-style trace waterfall shown full width below the panels.
	Trace *Trace `yaml:"trace"`
}

type Trace struct {
	Title   string      `yaml:"title" json:"title"`
	TraceID string      `yaml:"trace_id" json:"traceId"`
	Start   string      `yaml:"start" json:"start"` // display text, e.g. "2026-11-12 15:14:07.312"
	Spans   []TraceSpan `yaml:"spans" json:"spans"` // listed in display order
}

type TraceSpan struct {
	ID      string  `yaml:"id" json:"id"`
	Parent  string  `yaml:"parent" json:"parent"`
	Service string  `yaml:"service" json:"service"`
	Op      string  `yaml:"op" json:"op"`
	Start   float64 `yaml:"start" json:"start"` // ms from trace start
	Dur     float64 `yaml:"dur" json:"dur"`     // ms
}

type TimelineLane struct {
	Name    string         `yaml:"name"`
	Service string         `yaml:"service"`
	Spans   []TimelineSpan `yaml:"spans"`
}

type TimelineSpan struct {
	From  time.Time `yaml:"from"`
	To    time.Time `yaml:"to"`
	State string    `yaml:"state"` // Normal, Pending, Firing, NoData
}

type Connections struct {
	Title string     `yaml:"title" json:"title"`
	Left  []string   `yaml:"left" json:"left"`   // top to bottom
	Right []string   `yaml:"right" json:"right"` // top to bottom
	Edges []ConnEdge `yaml:"edges" json:"edges"`
	Color string     `yaml:"color" json:"color"` // one color for every curve
}

type ConnEdge struct {
	From string `yaml:"from" json:"from"`
	To   string `yaml:"to" json:"to"`
}

type Variable struct {
	Name  string `yaml:"name" json:"name"`
	Value string `yaml:"value" json:"value"` // current selection, e.g. All
}

type CustomPanel struct {
	ID          string       `yaml:"id"`
	Row         string       `yaml:"row"` // row title it is drawn under
	Title       string       `yaml:"title"`
	Unit        string       `yaml:"unit"`
	RightUnit   string       `yaml:"right_unit"`
	YMax        float64      `yaml:"y_max"`
	YMin        float64      `yaml:"y_min"` // bottom of the value axis when lines go below zero; 0 = zero
	YStep       float64      `yaml:"y_step"`
	RightYMax   float64      `yaml:"right_y_max"`
	RightYStep  float64      `yaml:"right_y_step"`
	LegendCalcs []string     `yaml:"legend_calcs"`
	ShowPoints  bool         `yaml:"show_points"`
	Lines       []CustomLine `yaml:"lines"`
	// Offset plots each line's value from `offset` earlier, like PromQL's
	// offset modifier; Query is the text shown under the title.
	Offset     time.Duration `yaml:"offset"`
	Query      string        `yaml:"query"`
	Annotation *Annotation   `yaml:"annotation"`
	// Stack draws lines stacked in order with fill between them (Grafana's
	// "Stack series: Normal"): each band's thickness is its value.
	Stack bool `yaml:"stack"`
	// PinTooltip freezes the shared crosshair tooltip open at this time.
	PinTooltip time.Time `yaml:"pin_tooltip"`
}

type CustomLine struct {
	Name   string       `yaml:"name"`
	Color  string       `yaml:"color"`
	Axis   string       `yaml:"axis"` // "" or right
	Dashed bool         `yaml:"dashed"`
	Start  *Time        `yaml:"start"` // no samples before
	End    *Time        `yaml:"end"`   // no samples after
	Points []PointValue `yaml:"points"`
	// Of derives this line from another line's points times Scale (e.g. a
	// "% of limit" copy of a memory line).
	Of    string  `yaml:"of"`
	Scale float64 `yaml:"scale"`
	// NegativeY plots the line below zero (Grafana's "Transform: Negative Y"
	// override, e.g. transmit under receive). Its points stay positive here.
	NegativeY bool `yaml:"negative_y"`
	// Dash is an SVG dash pattern for the line and its legend swatch, e.g.
	// "6 4" (dashed), "1.5 3" (dotted), "8 3 1.5 3" (dash-dot).
	Dash string `yaml:"dash"`
	// Jitter adds deterministic noise of up to ± this much to every sample.
	Jitter float64 `yaml:"jitter"`
}

type K8sPages struct {
	Namespace   string       `yaml:"namespace" json:"namespace"`
	Gateway     GatewayPanel `yaml:"gateway" json:"gateway"`
	Pods        []Pod        `yaml:"pods" json:"pods"`
	Deployments []Deployment `yaml:"deployments" json:"deployments"`
	Nodes       []Node       `yaml:"nodes" json:"nodes"`
	// Runbook is a short doc shown with the nodes (?view=nodes): a request
	// path diagram and a list of notes.
	Runbook Runbook `yaml:"runbook" json:"runbook"`
	// Topology, when set, replaces the nodes table and path boxes with a
	// service map: services, and the pods on each node at one moment.
	Topology *Topology `yaml:"topology" json:"topology,omitempty"`
}

type Topology struct {
	Title string     `yaml:"title" json:"title"`
	At    Time       `yaml:"at" json:"at"` // which pods to place: running at this time
	Edges []TopoEdge `yaml:"edges" json:"edges"`
}

// TopoEdge links two boxes by name: "client", "edge-gateway", or a
// Deployment (whose pods it then fans out to).
type TopoEdge struct {
	From  string `yaml:"from" json:"from"`
	To    string `yaml:"to" json:"to"`
	Label string `yaml:"label" json:"label"`
}

type Deployment struct {
	Name          string `yaml:"name" json:"name"`
	Ready         string `yaml:"ready" json:"ready"`
	Image         string `yaml:"image" json:"image"`
	MemoryRequest string `yaml:"memory_request" json:"memoryRequest"`
	MemoryLimit   string `yaml:"memory_limit" json:"memoryLimit"`
}

type Node struct {
	Name    string `yaml:"name" json:"name"`
	Status  string `yaml:"status" json:"status"`
	PodCIDR string `yaml:"pod_cidr" json:"podCIDR"`
	Zone    string `yaml:"zone" json:"zone"`
}

type Runbook struct {
	Title string   `yaml:"title" json:"title"`
	Path  []string `yaml:"path" json:"path"` // request path boxes, left to right
	Notes []string `yaml:"notes" json:"notes"`
}

// GatewayPanel shows, per upstream IP, when it received traffic and when it
// returned 5xx, as the gateway's access logs record it.
type GatewayPanel struct {
	Title string       `yaml:"title" json:"title"`
	Rows  []GatewayRow `yaml:"rows" json:"rows"`
}

type GatewayRow struct {
	IP     string   `yaml:"ip" json:"ip"`
	Active []TimeSpan `yaml:"active" json:"active"`
	Errors []TimeSpan `yaml:"errors" json:"errors"`
}

type TimeSpan struct {
	From Time `yaml:"from" json:"from"`
	To   Time `yaml:"to" json:"to"`
}



type Pod struct {
	Name       string `yaml:"name" json:"name"`
	Deployment string `yaml:"deployment" json:"deployment"`
	Image      string `yaml:"image" json:"image"`
	IP         string `yaml:"ip" json:"ip"`
	Node       string `yaml:"node" json:"node"`
	Start      Time   `yaml:"start" json:"start"`
	End        *Time  `yaml:"end" json:"end"`       // nil = still running
	Reason     string `yaml:"reason" json:"reason"` // why it ended, e.g. OOMKilled
}

type AlertingPage struct {
	Folder        string         `yaml:"folder" json:"folder,omitempty"` // rules header, e.g. "folder edge · group waf"
	Rules         []RuleCard     `yaml:"rules" json:"rules"`
	Policy        PolicyNode     `yaml:"policy" json:"policy"` // the root policy
	ContactPoints []ContactPoint `yaml:"contact_points" json:"contactPoints"`
	Schedule      Schedule       `yaml:"schedule" json:"schedule"`
}

type RuleCard struct {
	Name     string            `yaml:"name" json:"name"`
	Expr     string            `yaml:"expr" json:"expr"`
	For      string            `yaml:"for" json:"for"`
	Interval string            `yaml:"interval" json:"interval"`
	Labels   map[string]string `yaml:"labels" json:"labels"`
	Summary  string            `yaml:"summary" json:"summary"`
}

type PolicyNode struct {
	Matchers  []string     `yaml:"matchers" json:"matchers"` // e.g. team="search"
	Receiver  string       `yaml:"receiver" json:"receiver"`
	Continue  bool         `yaml:"continue" json:"continue"`
	GroupWait string       `yaml:"group_wait" json:"groupWait"`
	GroupBy   []string     `yaml:"group_by" json:"groupBy"`
	Children  []PolicyNode `yaml:"children" json:"children"`
}

type ContactPoint struct {
	Name        string `yaml:"name" json:"name"`
	Integration string `yaml:"integration" json:"integration"` // e.g. PagerDuty
	Target      string `yaml:"target" json:"target"`           // e.g. escalation policy or channel
}

type Schedule struct {
	Name      string          `yaml:"name" json:"name"`
	From      Time            `yaml:"from" json:"from"`
	To        Time            `yaml:"to" json:"to"`
	Layers    []ScheduleLayer `yaml:"layers" json:"layers"`
	Overrides []Shift         `yaml:"overrides" json:"overrides"`
}

type ScheduleLayer struct {
	Name   string  `yaml:"name" json:"name"`
	Shifts []Shift `yaml:"shifts" json:"shifts"`
}

type Shift struct {
	Who  string `yaml:"who" json:"who"`
	From Time   `yaml:"from" json:"from"`
	To   Time   `yaml:"to" json:"to"`
	Note string `yaml:"note" json:"note,omitempty"`
}

// Inspector is a Grafana-style query inspector. Requests are display rows;
// the selected one's response values come from the generator, so they are
// always the true data.
type Inspector struct {
	Panel    string             `yaml:"panel"` // panel title shown in the header
	Requests []InspectorRequest `yaml:"requests"`
	Selected int                `yaml:"selected"` // index into requests
	Notes    []string           `yaml:"notes"`    // lines in the selected request's stats box
	// Overrides replace the selected response's values at these times, e.g.
	// preliminary values a request saw before late samples arrived.
	Overrides []PointValue `yaml:"overrides"`
}

type InspectorRequest struct {
	Started  string        `yaml:"started"` // e.g. "12:10:00.104"
	Panel    string        `yaml:"panel"`
	RefID    string        `yaml:"ref_id"`
	Query    string        `yaml:"query"`
	Series   string        `yaml:"series"` // series ID the response holds
	From     Time          `yaml:"from"`
	To       Time          `yaml:"to"`
	Step     time.Duration `yaml:"step"`
	Cache    string        `yaml:"cache"`
	Status   int           `yaml:"status"`
	Duration string        `yaml:"duration"`
	Size     string        `yaml:"size"`
}

// Annotation is an annotation marker with its popover pinned open. The
// popover is drawn over the plot between BoxFrom and BoxTo.
type Annotation struct {
	At      Time     `yaml:"at"`
	BoxFrom Time     `yaml:"box_from"`
	BoxTo   Time     `yaml:"box_to"`
	Title   string   `yaml:"title"`
	Text    []string `yaml:"text"`
	Tags    []string `yaml:"tags"`
}

// Combined panel IDs.
const (
	RequestRatePanelID = "rps_by_service"
	LatencyPanelID     = "p99_by_service"
	ErrorsPanelID      = "errors_by_service"
)

func isCombinedPanel(id string) bool {
	return id == RequestRatePanelID || id == LatencyPanelID || id == ErrorsPanelID
}

// PanelOptions are display settings for one panel (not faults).
type PanelOptions struct {
	HiddenSeries []string `yaml:"hidden_series"` // legend entries toggled off (multi-series panels)
	YStep        float64  `yaml:"y_step"`        // value gridline spacing; 0 = automatic
	LegendCalcs  []string `yaml:"legend_calcs"`  // legend values to show: last, max (default both)
	ConnectNulls bool     `yaml:"connect_nulls"` // draw lines straight across missing samples
	ShowPoints   bool     `yaml:"show_points"`   // draw a marker at every sample
	YMax         float64  `yaml:"y_max"`         // fixed top of the value axis; 0 = automatic
	Colors       []string `yaml:"colors"`        // per-series colors, in service order (multi-series panels)
	BandsFrom    string   `yaml:"bands_from"`    // shade this alert's reported Pending/Firing history

	Title      string    `yaml:"title"`       // panel title override
	OnlySeries []string  `yaml:"only_series"` // keep only these services' lines (multi-series panels)
	Compare    []Compare `yaml:"compare"`     // time-shifted overlays, appended after the panel's own lines
	// The right value axis, used by lines with axis: right. Its tick labels
	// are tinted in the first right-axis line's color, as Grafana's "axis
	// color: series" does.
	RightYMax  float64 `yaml:"right_y_max"`
	RightYStep float64 `yaml:"right_y_step"`
	RightLabel string  `yaml:"right_label"` // optional rotated axis label

	Annotation *Annotation `yaml:"annotation"`
	// TimeOverride gives the panel its own relative range (Grafana's
	// "relative time" query option), shown as a "Last 20m" badge.
	TimeOverride time.Duration `yaml:"time_override"`
	// Offset queries every line `offset` earlier and plots it at the current
	// time, like PromQL `offset 3m`. Legend values follow the shifted data.
	Offset time.Duration `yaml:"offset"`
	Query  string        `yaml:"query"` // query text shown under the panel title
}

// Compare is a time-shifted copy of a series drawn on a panel, like a
// second query with `offset 1d` in Grafana.
type Compare struct {
	Series string        `yaml:"series"` // e.g. search/p99_latency
	Offset time.Duration `yaml:"offset"` // how far back, e.g. 24h
	Name   string        `yaml:"name"`   // legend name, e.g. "search (1d ago)"
	Axis   string        `yaml:"axis"`   // left (default) or right
	Dashed bool          `yaml:"dashed"`
}

// Fault types. Faults are applied to the presentation layer after alert
// evaluation and never change the underlying data or alert logic.
const (
	FaultAlertState       = "alert_state_override"
	FaultDisplayThreshold = "display_threshold_override"
	FaultStatValue        = "stat_value_override"
	FaultUnit             = "unit_override"
	// FaultIgnoreTimeOverride makes a stat card keep its time-override badge
	// but compute over the full dashboard range.
	FaultIgnoreTimeOverride = "ignore_time_override"
	// FaultReverseTime draws a panel's data mirrored in time while its axis
	// labels and legend values stay correct.
	FaultReverseTime = "reverse_time"
	// FaultTableJoin makes the services table compute one service's error
	// rate with another service's request rate (a join/sort-order bug).
	FaultTableJoin = "service_table_join"
	// FaultInterpolateNulls makes one rule's evaluation fill missing samples
	// by linear interpolation between neighbours before reducing. Unlike the
	// other faults it changes that rule's evaluated state, and everything the
	// UI shows for the rule (state, since, history, bands) follows from it.
	FaultInterpolateNulls = "interpolate_nulls"
	// FaultCoarseSampling makes alert evaluation and the services table read
	// only the samples on every `step` (e.g. each minute), so anything shorter
	// between them is missed. Panels still draw every sample.
	FaultCoarseSampling = "coarse_sampling"
	// FaultRightAxisLabels multiplies a panel's right-axis tick labels by
	// `value`; the lines are still drawn on the true scale.
	FaultRightAxisLabels = "right_axis_label_scale"
	// FaultSeriesSwap makes two lines on a panel draw each other's data;
	// legend names, colors and values stay with the right series.
	FaultSeriesSwap = "series_swap"
	// FaultStaleCache makes a panel line keep old cached values at the given
	// times instead of the re-fetched ones (an incremental-query merge bug).
	// Legend calcs and the query inspector response stay true.
	FaultStaleCache = "stale_cache_merge"
	// FaultAxisRange draws a panel with a time_override on the dashboard's
	// time axis: its data is squeezed under the shorter range's labels.
	FaultAxisRange = "axis_range_mismatch"
	// FaultTimeShift draws the named lines `offset` late: each shows the data
	// from `offset` earlier at every time, with no time-shift badge. Spacing
	// and point counts stay normal; legend calcs stay on the true data.
	FaultTimeShift = "hidden_time_shift"
)

// Units the frontend knows how to format.
var Units = []string{"reqps", "eps", "percent", "percentunit", "ms", "s", "short", "mib", "MBps"}

type Fault struct {
	Type  string `yaml:"type"`
	Alert string `yaml:"alert"` // alert_state_override
	State string `yaml:"state"` // alert_state_override
	// ActiveSince optionally sets the reported "active since" time for an
	// alert_state_override to Pending or Firing.
	ActiveSince *Time         `yaml:"active_since"`
	Panel       string        `yaml:"panel"`   // display_threshold_override, unit_override (series ID)
	Stat        string        `yaml:"stat"`    // stat_value_override, ignore_time_override
	Value       *float64      `yaml:"value"`   // display_threshold_override, stat_value_override; optional reported value for alert_state_override
	Unit        string        `yaml:"unit"`    // unit_override
	Service     string        `yaml:"service"` // service_table_join: the row that is wrong
	With        string        `yaml:"with"`    // service_table_join: whose request rate it divides by
	Step        time.Duration `yaml:"step"`    // coarse_sampling
	Series      []string      `yaml:"series"`  // series_swap: the two line names; stale_cache_merge: one
	Points      []PointValue  `yaml:"points"`  // stale_cache_merge: the cached values drawn
	Offset      time.Duration `yaml:"offset"`  // hidden_time_shift
}

func (f Fault) String() string {
	switch f.Type {
	case FaultAlertState:
		s := fmt.Sprintf("%s alert=%q state=%s", f.Type, f.Alert, f.State)
		if f.ActiveSince != nil {
			s += " active_since=" + f.ActiveSince.UTC().Format(time.RFC3339)
		}
		if f.Value != nil {
			s += fmt.Sprintf(" value=%g", *f.Value)
		}
		return s
	case FaultDisplayThreshold:
		return fmt.Sprintf("%s panel=%q value=%g", f.Type, f.Panel, *f.Value)
	case FaultStatValue:
		return fmt.Sprintf("%s stat=%q value=%g", f.Type, f.Stat, *f.Value)
	case FaultUnit:
		return fmt.Sprintf("%s panel=%q unit=%s", f.Type, f.Panel, f.Unit)
	case FaultIgnoreTimeOverride:
		return fmt.Sprintf("%s stat=%q", f.Type, f.Stat)
	case FaultReverseTime:
		return fmt.Sprintf("%s panel=%q", f.Type, f.Panel)
	case FaultTableJoin:
		return fmt.Sprintf("%s service=%q with=%q", f.Type, f.Service, f.With)
	case FaultInterpolateNulls:
		return fmt.Sprintf("%s alert=%q", f.Type, f.Alert)
	case FaultCoarseSampling:
		return fmt.Sprintf("%s step=%s", f.Type, f.Step)
	case FaultRightAxisLabels:
		return fmt.Sprintf("%s panel=%q value=%g", f.Type, f.Panel, *f.Value)
	case FaultSeriesSwap:
		return fmt.Sprintf("%s panel=%q series=%q", f.Type, f.Panel, f.Series)
	case FaultStaleCache:
		return fmt.Sprintf("%s panel=%q series=%q points=%d", f.Type, f.Panel, f.Series, len(f.Points))
	case FaultAxisRange:
		return fmt.Sprintf("%s panel=%q", f.Type, f.Panel)
	case FaultTimeShift:
		return fmt.Sprintf("%s panel=%q series=%q offset=%s", f.Type, f.Panel, f.Series, f.Offset)
	}
	return f.Type
}

func (s *Scenario) validate(c *Config, series, alerts map[string]bool) []error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf("scenario: "+format, a...)) }

	errs = append(errs, validateWindows("scenario", s.Incidents, s.Gaps, series)...)

	for i, ps := range s.Points {
		if !series[ps.Series] {
			add("points[%d]: unknown series %q", i, ps.Series)
		}
		if len(ps.Values) == 0 {
			add("points[%d]: values must not be empty", i)
		}
		if ps.Interpolate != "" && ps.Interpolate != "step" && ps.Interpolate != "linear" {
			add("points[%d]: interpolate must be step or linear", i)
		}
		for j := 1; j < len(ps.Values); j++ {
			if !ps.Values[j].At.After(ps.Values[j-1].At.Time) {
				add("points[%d]: values must be in increasing time order", i)
				break
			}
		}
	}

	for i, f := range s.Faults {
		switch f.Type {
		case FaultAlertState:
			if !alerts[f.Alert] {
				add("faults[%d]: unknown alert %q", i, f.Alert)
			}
			switch f.State {
			case "Normal", "Pending", "Firing", "NoData":
			default:
				add("faults[%d]: state must be Normal, Pending, Firing or NoData", i)
			}
			if f.ActiveSince != nil && f.State != "Pending" && f.State != "Firing" {
				add("faults[%d]: active_since only applies to Pending or Firing", i)
			}
		case FaultDisplayThreshold:
			if !series[f.Panel] {
				add("faults[%d]: unknown panel %q", i, f.Panel)
			} else if !panelHasRule(c, f.Panel) {
				add("faults[%d]: panel %q has no alert rule, so no threshold to override", i, f.Panel)
			}
			if f.Value == nil {
				add("faults[%d]: value is required", i)
			}
		case FaultStatValue:
			if ids := c.StatIDs(); !contains(ids, f.Stat) {
				add("faults[%d]: unknown stat %q (want one of %s)", i, f.Stat, strings.Join(ids, ", "))
			}
			if f.Value == nil {
				add("faults[%d]: value is required", i)
			}
		case FaultIgnoreTimeOverride:
			if spec, ok := c.statSpec(f.Stat); !ok || spec.Time == 0 {
				add("faults[%d]: stat %q must be a configured stat with a time override", i, f.Stat)
			}
		case FaultReverseTime:
			if !isCombinedPanel(f.Panel) && !series[f.Panel] {
				add("faults[%d]: unknown panel %q", i, f.Panel)
			}
		case FaultTableJoin:
			if !hasService(c, f.Service) || !hasService(c, f.With) || f.Service == f.With {
				add("faults[%d]: service and with must be two different services", i)
			}
		case FaultInterpolateNulls:
			if !alerts[f.Alert] {
				add("faults[%d]: unknown alert %q", i, f.Alert)
			}
		case FaultCoarseSampling:
			if f.Step <= 0 {
				add("faults[%d]: step must be positive", i)
			}
		case FaultRightAxisLabels:
			if !isCombinedPanel(f.Panel) || f.Value == nil || *f.Value <= 0 {
				add("faults[%d]: needs a combined panel and a positive value", i)
			}
		case FaultSeriesSwap:
			if !isCombinedPanel(f.Panel) || len(f.Series) != 2 {
				add("faults[%d]: needs a combined panel and two series names", i)
			}
		case FaultStaleCache:
			if !isCombinedPanel(f.Panel) || len(f.Series) != 1 || len(f.Points) == 0 {
				add("faults[%d]: needs a combined panel, one series name and points", i)
			}
		case FaultAxisRange:
			if s.Panels[f.Panel].TimeOverride <= 0 {
				add("faults[%d]: panel %q needs a time_override", i, f.Panel)
			}
		case FaultTimeShift:
			if f.Panel != LatencyPanelID || len(f.Series) == 0 || f.Offset <= 0 {
				add("faults[%d]: needs panel %s, series names and a positive offset", i, LatencyPanelID)
			}
		case FaultUnit:
			if !series[f.Panel] {
				add("faults[%d]: unknown panel %q", i, f.Panel)
			}
			if !contains(Units, f.Unit) {
				add("faults[%d]: unknown unit %q (want one of %s)", i, f.Unit, strings.Join(Units, ", "))
			}
		default:
			add("faults[%d]: unknown type %q", i, f.Type)
		}
	}

	if in := s.Inspector; in != nil {
		if in.Selected < 0 || in.Selected >= len(in.Requests) {
			add("inspector: selected must index requests")
		} else if r := in.Requests[in.Selected]; !series[r.Series] || r.Step <= 0 || !r.To.After(r.From.Time) {
			add("inspector: the selected request needs a known series, a step and from < to")
		}
	}

	if s.TimeZone != "" {
		if _, err := time.LoadLocation(s.TimeZone); err != nil {
			add("timezone: %v", err)
		}
	}
	if cn := s.Connections; cn != nil {
		for i, e := range cn.Edges {
			if !contains(cn.Left, e.From) || !contains(cn.Right, e.To) {
				add("connections.edges[%d]: %s -> %s must link a left node to a right node", i, e.From, e.To)
			}
		}
	}
	for i, v := range s.Variables {
		if v.Name == "" || v.Value == "" {
			add("variables[%d]: name and value are required", i)
		}
	}

	services := map[string]bool{}
	for _, svc := range c.Metrics.Services {
		services[svc.Name] = true
	}
	for id, opt := range s.Panels {
		if !isCombinedPanel(id) && !series[id] {
			add("panels: unknown panel %q", id)
		}
		for _, c := range opt.LegendCalcs {
			if c != "last" && c != "max" && c != "none" {
				add("panels %q: legend_calcs entries must be last, max or none", id)
			}
		}
		if opt.BandsFrom != "" && !alerts[opt.BandsFrom] {
			add("panels %q: bands_from has unknown alert %q", id, opt.BandsFrom)
		}
		if opt.YMax < 0 {
			add("panels %q: y_max must not be negative", id)
		}
		for _, name := range opt.HiddenSeries {
			if !services[name] {
				add("panels %q: hidden_series has unknown service %q", id, name)
			}
		}
		if opt.YStep < 0 || opt.RightYStep < 0 || opt.RightYMax < 0 {
			add("panels %q: y_step, right_y_step and right_y_max must not be negative", id)
		}
		for _, name := range opt.OnlySeries {
			if !services[name] {
				add("panels %q: only_series has unknown service %q", id, name)
			}
		}
		for i, cmp := range opt.Compare {
			if !series[cmp.Series] {
				add("panels %q: compare[%d]: unknown series %q", id, i, cmp.Series)
			}
			if cmp.Offset <= 0 || cmp.Name == "" {
				add("panels %q: compare[%d]: offset must be positive and name set", id, i)
			}
			if cmp.Axis != "" && cmp.Axis != "left" && cmp.Axis != "right" {
				add("panels %q: compare[%d]: axis must be left or right", id, i)
			}
		}
	}
	return errs
}

func hasService(c *Config, name string) bool {
	for _, s := range c.Metrics.Services {
		if s.Name == name {
			return true
		}
	}
	return false
}

func panelHasRule(c *Config, series string) bool {
	for _, r := range c.Alerts {
		if r.Series() == series {
			return true
		}
	}
	return false
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
