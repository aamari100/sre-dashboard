// Package dashboard builds the view model the frontend renders. Alert rules
// are evaluated correctly first; scenario faults are then applied to the view
// only, so they never affect data or alert logic.
package dashboard

import (
	"fmt"
	"hash/fnv"
	"math"
	"strings"
	"time"

	"sredashboard/internal/alerting"
	"sredashboard/internal/config"
	"sredashboard/internal/metrics"
)

// MaxPoints caps points per series in one response.
const MaxPoints = 5000

// steps are the candidate panel steps, smallest first.
var steps = []time.Duration{
	15 * time.Second, 30 * time.Second, time.Minute, 2 * time.Minute,
	5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour,
}

// AutoStep picks the smallest step that keeps a range at or under ~400
// points: 15m→15s, 1h→15s, 6h→1m, 24h→5m.
func AutoStep(rng, resolution time.Duration) time.Duration {
	for _, s := range steps {
		if s >= resolution && rng/s <= 400 {
			return s
		}
	}
	return steps[len(steps)-1]
}

type View struct {
	Environment string `json:"environment"`
	Live        bool   `json:"live"`
	Now         int64  `json:"now"`
	From        int64  `json:"from"`
	Range       string `json:"range"`           // e.g. "6h"
	Step        int64  `json:"step"`            // ms
	XStep       int64  `json:"xStep,omitempty"` // ms between time gridlines; 0 = automatic
	XLabelStep  int64  `json:"xLabelStep,omitempty"`
	// AlertGroup and EvalInterval describe the rule group on the alert table.
	AlertGroup   string       `json:"alertGroup,omitempty"`
	EvalInterval string       `json:"evalInterval"`
	Stats        []Stat       `json:"stats"`
	Rows         []Row        `json:"rows"`
	Alerts       []Alert      `json:"alerts"`
	Services     []ServiceRow `json:"services"`
	// ServiceWindow is set when the services table shows averages over it.
	ServiceWindow string               `json:"serviceWindow,omitempty"`
	Inspector     *InspectorView       `json:"inspector,omitempty"`
	HideAlerts    bool                 `json:"hideAlerts,omitempty"`
	Alerting      *config.AlertingPage `json:"alerting,omitempty"`
	K8s           *config.K8sPages     `json:"k8s,omitempty"`
	Title         string               `json:"title,omitempty"`
	TimeZone      string               `json:"timezone,omitempty"` // IANA name; "" = UTC
	TimeZoneHide  bool                 `json:"timezoneHidden,omitempty"`
	Variables     []config.Variable    `json:"variables,omitempty"`
	HideSidebar   bool                 `json:"hideSidebar,omitempty"`
	Greyscale     bool                 `json:"greyscale,omitempty"`
	Connections   *config.Connections  `json:"connections,omitempty"`
	Timeline      []TimelineLane       `json:"timeline,omitempty"` // pinned alert state timeline
	Trace         *config.Trace        `json:"trace,omitempty"`    // trace waterfall
}

type TimelineLane struct {
	Name    string `json:"name"`
	Service string `json:"service"`
	History []Span `json:"history"`
}

// InspectorView is the query inspector page: a request log and the raw
// Prometheus response of the selected request.
type InspectorView struct {
	Panel    string             `json:"panel"`
	Requests []InspectorRequest `json:"requests"`
	Selected int                `json:"selected"`
	Notes    []string           `json:"notes,omitempty"`
	Response PromResponse       `json:"response"`
}

type InspectorRequest struct {
	Started  string `json:"started"`
	Panel    string `json:"panel"`
	RefID    string `json:"refId"`
	Query    string `json:"query"`
	From     int64  `json:"from"` // unix ms
	To       int64  `json:"to"`
	Step     int64  `json:"step"` // seconds
	Cache    string `json:"cache"`
	Status   int    `json:"status"`
	Duration string `json:"duration"`
	Size     string `json:"size"`
}

// PromResponse mirrors a Prometheus query_range matrix with one series:
// values are [unix seconds, "value"] pairs.
type PromResponse struct {
	Metric map[string]string `json:"metric"`
	Values [][2]any          `json:"values"`
}

type Annotation struct {
	T       int64    `json:"t"`
	BoxFrom int64    `json:"boxFrom"`
	BoxTo   int64    `json:"boxTo"`
	Title   string   `json:"title"`
	Text    []string `json:"text,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

type Stat struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Value    *float64 `json:"value"`
	Unit     string   `json:"unit"`
	Status   string   `json:"status"` // ok | warning | critical | neutral | nodata
	Subtitle string   `json:"subtitle,omitempty"`
	Reducer  string   `json:"reducer"`                // last | max | min | avg
	TimeOver string   `json:"timeOverride,omitempty"` // relative time override shown as a badge, e.g. "1h"
}

type Row struct {
	Title  string  `json:"title"`
	Panels []Panel `json:"panels"`
}

type Panel struct {
	ID        string          `json:"id"` // series ID, or a panel name for multi-series panels
	Title     string          `json:"title"`
	Unit      string          `json:"unit"`
	Points    []metrics.Point `json:"points,omitempty"` // single-series panels
	Series    []Line          `json:"series,omitempty"` // multi-series panels
	Threshold *Threshold      `json:"threshold"`
	Bands     []Span          `json:"bands"`           // Pending/Firing periods of the panel's alert
	YStep     float64         `json:"yStep,omitempty"` // value gridline spacing; 0 = automatic
	Calcs     Calcs           `json:"calcs"`           // legend values for single-series panels
	// LegendCalcs lists which legend values to show (last, max); empty = both.
	LegendCalcs  []string `json:"legendCalcs,omitempty"`
	ConnectNulls bool     `json:"connectNulls,omitempty"` // draw across missing samples (display only)
	ShowPoints   bool     `json:"showPoints,omitempty"`   // marker at every sample
	YMax         float64  `json:"yMax,omitempty"`         // fixed top of the value axis
	YMin         float64  `json:"yMin,omitempty"`         // bottom of the value axis when below zero
	Colors       []string `json:"colors,omitempty"`       // per-series colors, in series order
	RightYMax    float64  `json:"rightYMax,omitempty"`    // right value axis (lines with axis "right")
	RightYStep   float64  `json:"rightYStep,omitempty"`
	RightLabel   string   `json:"rightLabel,omitempty"`
	RightUnit    string   `json:"rightUnit,omitempty"` // unit of right-axis lines; "" = Unit
	// RightLabelScale multiplies the right-axis tick labels (fault); 0 = 1.
	RightLabelScale float64     `json:"rightLabelScale,omitempty"`
	Annotation      *Annotation `json:"annotation,omitempty"` // pinned-open annotation popover
	// TimeOverride is the panel's own relative range ("20m"), and From the
	// start of its time axis (unix ms); 0 = the dashboard's.
	TimeOverride string `json:"timeOverride,omitempty"`
	From         int64  `json:"from,omitempty"`
	Query        string `json:"query,omitempty"` // query text shown under the title
	Stack        bool   `json:"stack,omitempty"` // lines stacked in order, filled between
	PinTooltip   int64  `json:"pinTooltip,omitempty"` // crosshair tooltip pinned at this time (unix ms)
}

// Line is one series on a multi-series panel.
type Line struct {
	Name   string          `json:"name"`
	Points []metrics.Point `json:"points"`
	Hidden bool            `json:"hidden,omitempty"` // toggled off in the legend
	Calcs  Calcs           `json:"calcs"`
	Axis   string          `json:"axis,omitempty"` // "right" for the right value axis
	Dashed bool            `json:"dashed,omitempty"`
	Dash   string          `json:"dash,omitempty"` // SVG dash pattern; overrides Dashed
}

// Calcs are legend values, computed from the data before any display fault,
// like Grafana's legend calculations.
type Calcs struct {
	Last  *float64 `json:"last"` // last non-null value
	LastT int64    `json:"lastT"`
	Max   *float64 `json:"max"`
}

func calcs(pts []metrics.Point) Calcs {
	var c Calcs
	for _, p := range pts {
		if p.V == nil {
			continue
		}
		v := *p.V
		c.Last, c.LastT = &v, p.T
		if c.Max == nil || v > *c.Max {
			m := v
			c.Max = &m
		}
	}
	return c
}

// Combined multi-series panel IDs.
const (
	LatencyPanelID     = config.LatencyPanelID
	RequestRatePanelID = config.RequestRatePanelID
	ErrorsPanelID      = config.ErrorsPanelID
)

type Threshold struct {
	Value    float64 `json:"value"`
	Op       string  `json:"op"`
	Severity string  `json:"severity"`
}

type Alert struct {
	Name        string   `json:"name"`
	Service     string   `json:"service"`
	Metric      string   `json:"metric"`
	Unit        string   `json:"unit"`
	Severity    string   `json:"severity"`
	Summary     string   `json:"summary"`
	Op          string   `json:"op"`
	Threshold   float64  `json:"threshold"`
	For         string   `json:"for"`
	Reducer     string   `json:"reducer"`
	Window      string   `json:"window"`
	Expr        string   `json:"expr,omitempty"` // PromQL shown for the rule
	NoData      string   `json:"noData"`         // rule's no_data_state: normal | nodata | alerting
	State       string   `json:"state"`
	ActiveSince *int64   `json:"activeSince"`
	Value       *float64 `json:"value"`
	LastEval    int64    `json:"lastEval"`
	History     []Span   `json:"history"`
}

type Span struct {
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	State string `json:"state"`
}

type ServiceRow struct {
	Name  string `json:"name"`
	Cells []Cell `json:"cells"`
}

type Cell struct {
	Metric string   `json:"metric"`
	Unit   string   `json:"unit"`
	Value  *float64 `json:"value"`
	State  string   `json:"state"` // state of the alert on this series, or "" if none
}

type Builder struct {
	cfg *config.Config
	gen *metrics.Generator
}

func New(cfg *config.Config, gen *metrics.Generator) *Builder {
	return &Builder{cfg: cfg, gen: gen}
}

// DefaultRange is the dashboard range used when a request names none.
func (b *Builder) DefaultRange() time.Duration {
	if sc := b.cfg.Scenario; sc != nil && sc.Range > 0 {
		return sc.Range
	}
	return time.Hour
}

// Evaluate returns the true alert results, keyed by rule name. It is exported
// so tests can compare the evaluator's output with what the view reports.
func (b *Builder) Evaluate(now time.Time, rng time.Duration) map[string]alerting.Result {
	return b.evaluate(now, rng, false)
}

// evaluate runs every rule. With faults set, rules targeted by an
// interpolate_nulls fault see their gaps filled by linear interpolation; the
// evaluator itself is unchanged, only the samples it is fed differ.
func (b *Builder) evaluate(now time.Time, rng time.Duration, faults bool) map[string]alerting.Result {
	interpolate := map[string]bool{}
	if faults {
		for _, f := range b.faults() {
			if f.Type == config.FaultInterpolateNulls {
				interpolate[f.Alert] = true
			}
		}
	}
	out := map[string]alerting.Result{}
	for _, r := range b.cfg.Alerts {
		out[r.Name] = b.evaluateRule(r, now, rng, interpolate[r.Name], faults)
	}
	return out
}

// coarseStep is the coarse_sampling fault's step, or 0 without one.
func (b *Builder) coarseStep() time.Duration {
	for _, f := range b.faults() {
		if f.Type == config.FaultCoarseSampling {
			return f.Step
		}
	}
	return 0
}

// sampler reads a series; with faults set and a coarse_sampling fault, only
// samples on its step exist.
func (b *Builder) sampler(series string, faults bool) alerting.Sampler {
	step := b.coarseStep()
	return func(t time.Time) (float64, bool) {
		if faults && step > 0 && t.UnixMilli()%step.Milliseconds() != 0 {
			return 0, false
		}
		return b.gen.Value(series, t)
	}
}

func (b *Builder) evaluateRule(r config.Rule, now time.Time, rng time.Duration, interpolate, faults bool) alerting.Result {
	sample := b.sampler(r.Series(), faults)
	if interpolate {
		sample = interpolated(sample, b.gen.Resolution())
	}
	return alerting.Evaluate(r, sample, alerting.Options{
		Interval:    b.cfg.Alerting.Interval,
		Resolution:  b.gen.Resolution(),
		Start:       now.Add(-max(rng, 6*time.Hour) - r.For - r.Window),
		HistoryFrom: now.Add(-rng),
		Now:         now,
	})
}

// interpolated fills a missing sample with a straight line between the
// nearest real samples before and after it (up to 30 minutes away).
func interpolated(get alerting.Sampler, res time.Duration) alerting.Sampler {
	const reach = 30 * time.Minute
	return func(t time.Time) (float64, bool) {
		if v, ok := get(t); ok {
			return v, true
		}
		var pv, nv float64
		var pt, nt time.Time
		for d := res; d <= reach && pt.IsZero(); d += res {
			if v, ok := get(t.Add(-d)); ok {
				pv, pt = v, t.Add(-d)
			}
		}
		for d := res; d <= reach && nt.IsZero(); d += res {
			if v, ok := get(t.Add(d)); ok {
				nv, nt = v, t.Add(d)
			}
		}
		if pt.IsZero() || nt.IsZero() {
			return 0, false
		}
		return pv + (nv-pv)*float64(t.Sub(pt))/float64(nt.Sub(pt)), true
	}
}

// EvaluatorReport describes, for each rule with an interpolate_nulls fault,
// its correct and faulty state history over the range, plus the correct
// result of the same rule definition applied to every other service.
func (b *Builder) EvaluatorReport(now time.Time, rng time.Duration) []string {
	var lines []string
	for _, f := range b.faults() {
		if f.Type != config.FaultInterpolateNulls {
			continue
		}
		for _, r := range b.cfg.Alerts {
			if r.Name != f.Alert {
				continue
			}
			lines = append(lines,
				fmt.Sprintf("%s correct (nulls skipped): %s", r.Name, fmtHistory(b.evaluateRule(r, now, rng, false, false).History)),
				fmt.Sprintf("%s faulty (interpolated):  %s", r.Name, fmtHistory(b.evaluateRule(r, now, rng, true, false).History)))
			for _, s := range b.cfg.Metrics.Services {
				if s.Name == r.Service {
					continue
				}
				other := r
				other.Service = s.Name
				lines = append(lines, fmt.Sprintf("  same rule on %s (correct): %s", s.Name, fmtHistory(b.evaluateRule(other, now, rng, false, false).History)))
			}
		}
	}
	if sc := b.cfg.Scenario; sc != nil && sc.ServiceWindow > 0 && b.coarseStep() > 0 {
		for _, s := range b.cfg.Metrics.Services {
			id := config.SeriesID(s.Name, config.P99Latency)
			t, _ := b.windowAvg(id, now, sc.ServiceWindow, false)
			f, _ := b.windowAvg(id, now, sc.ServiceWindow, true)
			lines = append(lines, fmt.Sprintf("%s p99 avg %s: true %.2f, services table %.2f", s.Name, fmtDuration(sc.ServiceWindow), t, f))
		}
		for _, r := range b.cfg.Alerts {
			t, f := b.evaluateRule(r, now, rng, false, false), b.evaluateRule(r, now, rng, false, true)
			lines = append(lines, fmt.Sprintf("%s value: true %.2f %s, alert table %.2f %s", r.Name, t.Value, t.State, f.Value, f.State))
		}
	}
	return lines
}

// windowAvg averages a series' samples in (now-window, now].
func (b *Builder) windowAvg(series string, now time.Time, window time.Duration, faults bool) (float64, bool) {
	get := b.sampler(series, faults)
	res := b.gen.Resolution()
	sum, n := 0.0, 0
	for t := now; t.After(now.Add(-window)); t = t.Add(-res) {
		if v, ok := get(t); ok {
			sum += v
			n++
		}
	}
	if n == 0 {
		return 0, false
	}
	return math.Round(sum/float64(n)*1e4) / 1e4, true
}

func fmtHistory(spans []alerting.Span) string {
	var parts []string
	for _, s := range spans {
		parts = append(parts, fmt.Sprintf("%s %s-%s", s.State, s.From.UTC().Format("15:04"), s.To.UTC().Format("15:04")))
	}
	return strings.Join(parts, ", ")
}

func (b *Builder) Build(now time.Time, rng time.Duration, live bool) (*View, error) {
	step := AutoStep(rng, b.gen.Resolution())
	if rng/step > MaxPoints {
		return nil, fmt.Errorf("range %s needs more than %d points", rng, MaxPoints)
	}
	from := now.Add(-rng)
	results := b.evaluate(now, rng, true)

	v := &View{
		Environment:  b.cfg.Environment,
		Live:         live,
		Now:          now.UnixMilli(),
		From:         from.UnixMilli(),
		Range:        fmtDuration(rng),
		Step:         step.Milliseconds(),
		AlertGroup:   b.cfg.Alerting.Group,
		EvalInterval: fmtDuration(b.cfg.Alerting.Interval),
	}
	sc := b.cfg.Scenario
	if sc != nil {
		v.XStep = sc.XStep.Milliseconds()
		v.XLabelStep = sc.XLabelStep.Milliseconds()
		if sc.ServiceWindow > 0 {
			v.ServiceWindow = fmtDuration(sc.ServiceWindow)
		}
	}

	for _, r := range b.cfg.Alerts {
		v.Alerts = append(v.Alerts, alertView(r, results[r.Name]))
	}

	combined := map[string]bool{
		config.RequestRate: sc != nil && sc.CombinedRequestRate,
		config.P99Latency:  sc != nil && sc.CombinedLatency,
	}
	if combined[config.RequestRate] {
		p, err := b.combinedPanel(RequestRatePanelID, "Request rate by service", config.RequestRate, from, now, step)
		if err != nil {
			return nil, err
		}
		v.Rows = append(v.Rows, Row{Title: "traffic", Panels: []Panel{p}})
	}
	if combined[config.P99Latency] {
		p, err := b.combinedPanel(LatencyPanelID, "p99 latency by service", config.P99Latency, from, now, step)
		if err != nil {
			return nil, err
		}
		v.Rows = append(v.Rows, Row{Title: "latency", Panels: []Panel{p}})
	}
	if sc != nil && sc.CombinedErrors {
		p, err := b.errorsPanel(from, now, step)
		if err != nil {
			return nil, err
		}
		v.Rows = append(v.Rows, Row{Title: "errors", Panels: []Panel{p}})
	}

	if sc != nil {
		for _, cp := range sc.CustomPanels {
			p := customPanel(cp, from, now, step)
			if n := len(v.Rows); n > 0 && v.Rows[n-1].Title == cp.Row {
				v.Rows[n-1].Panels = append(v.Rows[n-1].Panels, p)
			} else {
				v.Rows = append(v.Rows, Row{Title: cp.Row, Panels: []Panel{p}})
			}
		}
	}

	for _, s := range b.cfg.Metrics.Services {
		if sc != nil && sc.HideServiceRows {
			break
		}
		row := Row{Title: s.Name}
		for _, m := range config.ServiceMetrics {
			if combined[m] {
				continue
			}
			p, err := b.panel(config.SeriesID(s.Name, m), from, now, step, v.Alerts)
			if err != nil {
				return nil, err
			}
			row.Panels = append(row.Panels, p)
		}
		v.Rows = append(v.Rows, row)
	}
	if sc == nil || !sc.HideHostRow {
		hostRow := Row{Title: "host"}
		for _, m := range config.HostMetrics {
			p, err := b.panel(config.SeriesID(config.HostService, m), from, now, step, v.Alerts)
			if err != nil {
				return nil, err
			}
			hostRow.Panels = append(hostRow.Panels, p)
		}
		v.Rows = append(v.Rows, hostRow)
	}
	b.applyPanelOptions(v)

	// Faults that change reported alert state go first, so stats and the
	// service table derived from alerts agree with the alert table.
	b.applyAlertFaults(v)
	v.Services = b.services(now, v.Alerts)
	if len(b.cfg.Stats) > 0 {
		v.Stats = b.configuredStats(now, rng)
	} else {
		v.Stats = b.stats(now, v.Alerts)
		for i := range v.Stats {
			v.Stats[i].Reducer = "last" // built-in cards show current values
		}
	}
	b.applyViewFaults(v)
	for i := range v.Stats {
		v.Stats[i].Status = statStatus(v.Stats[i].ID, v.Stats[i].Value)
	}
	if sc != nil && sc.Inspector != nil {
		v.Inspector = b.inspector(sc.Inspector)
	}
	if sc != nil {
		v.HideAlerts, v.Alerting, v.K8s = sc.HideAlerts, sc.Alerting, sc.K8s
		v.Title, v.TimeZone, v.Variables, v.HideSidebar = sc.Title, sc.TimeZone, sc.Variables, sc.HideSidebar
		v.TimeZoneHide, v.Greyscale, v.Connections = sc.TimeZoneBrowser, sc.Greyscale, sc.Connections
		v.Trace = sc.Trace
		for _, l := range sc.Timeline {
			lane := TimelineLane{Name: l.Name, Service: l.Service, History: []Span{}}
			for _, s := range l.Spans {
				lane.History = append(lane.History, Span{From: s.From.UnixMilli(), To: s.To.UnixMilli(), State: s.State})
			}
			v.Timeline = append(v.Timeline, lane)
		}
		if sc.HideStats {
			v.Stats = []Stat{}
		}
	}
	return v, nil
}

// customPanel samples each line's pinned points (held until the next one)
// every step; a line has no samples outside its start/end.
func customPanel(cp config.CustomPanel, from, now time.Time, step time.Duration) Panel {
	p := Panel{
		ID: cp.ID, Title: cp.Title, Unit: cp.Unit, RightUnit: cp.RightUnit, Bands: []Span{},
		YMax: cp.YMax, YMin: cp.YMin, YStep: cp.YStep, RightYMax: cp.RightYMax, RightYStep: cp.RightYStep,
		LegendCalcs: cp.LegendCalcs, ShowPoints: cp.ShowPoints, Query: cp.Query, Stack: cp.Stack,
	}
	if !cp.PinTooltip.IsZero() {
		p.PinTooltip = cp.PinTooltip.UnixMilli()
	}
	if a := cp.Annotation; a != nil {
		p.Annotation = &Annotation{
			T: a.At.UnixMilli(), BoxFrom: a.BoxFrom.UnixMilli(), BoxTo: a.BoxTo.UnixMilli(),
			Title: a.Title, Text: a.Text, Tags: a.Tags,
		}
	}
	byName := map[string]config.CustomLine{}
	for _, l := range cp.Lines {
		byName[l.Name] = l
	}
	for _, l := range cp.Lines {
		src, scale := l, 1.0
		if l.Of != "" {
			src, scale = byName[l.Of], l.Scale
		}
		if l.NegativeY {
			scale = -scale
		}
		var pts []metrics.Point
		for t := from.Truncate(step); !t.After(now); t = t.Add(step) {
			pt := metrics.Point{T: t.UnixMilli()}
			at := t.Add(-cp.Offset)
			if (src.Start == nil || !at.Before(src.Start.Time)) && (src.End == nil || !at.After(src.End.Time)) {
				for _, pv := range src.Points {
					if pv.At.After(at) {
						break
					}
					if pv.Value != nil {
						v := math.Round((*pv.Value+jitter(l.Name, t, l.Jitter))*scale*100) / 100
						pt.V = &v
					}
				}
			}
			pts = append(pts, pt)
		}
		axis := l.Axis
		if axis == "left" {
			axis = ""
		}
		p.Series = append(p.Series, Line{Name: l.Name, Points: pts, Calcs: calcs(pts), Axis: axis, Dashed: l.Dashed, Dash: l.Dash})
		p.Colors = append(p.Colors, l.Color)
	}
	return p
}

// jitter is deterministic noise in [-amp, amp] for a line at time t.
func jitter(name string, t time.Time, amp float64) float64 {
	if amp == 0 {
		return 0
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "%s@%d", name, t.Unix())
	return (float64(h.Sum64()%2001)/1000 - 1) * amp
}

func (b *Builder) inspector(in *config.Inspector) *InspectorView {
	iv := &InspectorView{Panel: in.Panel, Selected: in.Selected, Notes: in.Notes}
	for _, r := range in.Requests {
		iv.Requests = append(iv.Requests, InspectorRequest{
			Started: r.Started, Panel: r.Panel, RefID: r.RefID, Query: r.Query,
			From: r.From.UnixMilli(), To: r.To.UnixMilli(), Step: int64(r.Step.Seconds()),
			Cache: r.Cache, Status: r.Status, Duration: r.Duration, Size: r.Size,
		})
	}
	sel := in.Requests[in.Selected]
	overrides := map[int64]float64{}
	for _, pv := range in.Overrides {
		if pv.Value != nil {
			overrides[pv.At.Unix()] = *pv.Value
		}
	}
	iv.Response.Metric = map[string]string{"service": strings.Split(sel.Series, "/")[0]}
	iv.Response.Values = [][2]any{}
	for t := sel.From.Time; !t.After(sel.To.Time); t = t.Add(sel.Step) {
		if v, ok := overrides[t.Unix()]; ok {
			iv.Response.Values = append(iv.Response.Values, [2]any{t.Unix(), fmt.Sprintf("%g", v)})
		} else if v, ok := b.gen.Value(sel.Series, t); ok {
			iv.Response.Values = append(iv.Response.Values, [2]any{t.Unix(), fmt.Sprintf("%g", v)})
		}
	}
	return iv
}

func alertView(r config.Rule, res alerting.Result) Alert {
	a := Alert{
		Name:      r.Name,
		Service:   r.Service,
		Metric:    r.Metric,
		Unit:      config.Unit(r.Metric),
		Severity:  r.Severity,
		Summary:   r.Summary,
		Op:        r.Op,
		Threshold: r.Threshold,
		For:       fmtDuration(r.For),
		Reducer:   r.Reducer,
		Window:    fmtDuration(r.Window),
		Expr:      r.Expr,
		NoData:    r.NoDataState,
		State:     string(res.State),
		LastEval:  res.LastEval.UnixMilli(),
	}
	if !res.ActiveSince.IsZero() {
		ms := res.ActiveSince.UnixMilli()
		a.ActiveSince = &ms
	}
	if res.HasValue {
		v := res.Value
		a.Value = &v
	}
	for _, s := range res.History {
		a.History = append(a.History, Span{From: s.From.UnixMilli(), To: s.To.UnixMilli(), State: string(s.State)})
	}
	return a
}

// combinedPanel puts every service's line for one metric on one panel,
// Grafana-style, with no thresholds (each service's rule has its own).
func (b *Builder) combinedPanel(id, title, metric string, from, now time.Time, step time.Duration) (Panel, error) {
	p := Panel{ID: id, Title: title, Unit: config.Unit(metric), Bands: []Span{}}
	for _, s := range b.cfg.Metrics.Services {
		pts, err := b.gen.Range(config.SeriesID(s.Name, metric), from, now, step)
		if err != nil {
			return Panel{}, err
		}
		p.Series = append(p.Series, Line{Name: s.Name, Points: pts, Calcs: calcs(pts)})
	}
	return p, nil
}

// errorsPanel plots failed requests per second for every service, derived as
// request rate x error rate at each point.
func (b *Builder) errorsPanel(from, now time.Time, step time.Duration) (Panel, error) {
	p := Panel{ID: ErrorsPanelID, Title: "Errors/s by service", Unit: "eps", Bands: []Span{}}
	for _, s := range b.cfg.Metrics.Services {
		rps, err := b.gen.Range(config.SeriesID(s.Name, config.RequestRate), from, now, step)
		if err != nil {
			return Panel{}, err
		}
		errPct, err := b.gen.Range(config.SeriesID(s.Name, config.ErrorRate), from, now, step)
		if err != nil {
			return Panel{}, err
		}
		pts := make([]metrics.Point, len(rps))
		for i := range rps {
			pts[i].T = rps[i].T
			if rps[i].V != nil && errPct[i].V != nil {
				v := math.Round(*rps[i].V**errPct[i].V/100*1e4) / 1e4
				pts[i].V = &v
			}
		}
		p.Series = append(p.Series, Line{Name: s.Name, Points: pts, Calcs: calcs(pts)})
	}
	return p, nil
}

func (b *Builder) panel(id string, from, now time.Time, step time.Duration, alerts []Alert) (Panel, error) {
	info, _ := b.gen.Info(id)
	pts, err := b.gen.Range(id, from, now, step)
	if err != nil {
		return Panel{}, err
	}
	p := Panel{ID: id, Title: metricTitle(info.Metric), Unit: info.Unit, Points: pts, Bands: []Span{}, Calcs: calcs(pts)}
	for _, a := range alerts {
		if config.SeriesID(a.Service, a.Metric) != id {
			continue
		}
		if p.Threshold == nil {
			p.Threshold = &Threshold{Value: a.Threshold, Op: a.Op, Severity: a.Severity}
		}
		if b.cfg.Scenario != nil && b.cfg.Scenario.HideBands {
			continue
		}
		for _, s := range a.History {
			if s.State == string(alerting.Pending) || s.State == string(alerting.Firing) {
				p.Bands = append(p.Bands, s)
			}
		}
	}
	return p, nil
}

func (b *Builder) services(now time.Time, alerts []Alert) []ServiceRow {
	var rows []ServiceRow
	for _, s := range b.cfg.Metrics.Services {
		row := ServiceRow{Name: s.Name}
		for _, m := range config.ServiceMetrics {
			c := Cell{Metric: m, Unit: config.Unit(m), State: worstState(alerts, s.Name, m)}
			id := config.SeriesID(s.Name, m)
			if sc := b.cfg.Scenario; sc != nil && sc.ServiceWindow > 0 {
				if val, ok := b.windowAvg(id, now, sc.ServiceWindow, true); ok {
					c.Value = &val
				}
			} else if val, ok := b.gen.Value(id, now); ok {
				c.Value = &val
			}
			row.Cells = append(row.Cells, c)
		}
		rows = append(rows, row)
	}
	return rows
}

func worstState(alerts []Alert, service, metric string) string {
	rank := map[string]int{"": 0, "Normal": 1, "NoData": 2, "Pending": 3, "Firing": 4}
	worst := ""
	for _, a := range alerts {
		if a.Service == service && a.Metric == metric && rank[a.State] > rank[worst] {
			worst = a.State
		}
	}
	return worst
}

func (b *Builder) stats(now time.Time, alerts []Alert) []Stat {
	var totalRPS, weightedErr, worstP99 float64
	var haveRPS, haveP99 bool
	worstSvc := ""
	for _, s := range b.cfg.Metrics.Services {
		rps, okR := b.gen.Value(config.SeriesID(s.Name, config.RequestRate), now)
		errPct, okE := b.gen.Value(config.SeriesID(s.Name, config.ErrorRate), now)
		p99, okP := b.gen.Value(config.SeriesID(s.Name, config.P99Latency), now)
		if okR {
			totalRPS += rps
			haveRPS = true
			if okE {
				weightedErr += rps * errPct
			}
		}
		if okP && p99 > worstP99 {
			worstP99, worstSvc, haveP99 = p99, s.Name, true
		}
	}

	firing, pending := 0, 0
	for _, a := range alerts {
		switch a.State {
		case string(alerting.Firing):
			firing++
		case string(alerting.Pending):
			pending++
		}
	}

	opt := func(v float64, ok bool) *float64 {
		if !ok {
			return nil
		}
		v = math.Round(v*1e4) / 1e4
		return &v
	}
	cpu, okC := b.gen.Value(config.SeriesID(config.HostService, config.CPU), now)
	mem, okM := b.gen.Value(config.SeriesID(config.HostService, config.Memory), now)
	errPct := 0.0
	if totalRPS > 0 {
		errPct = weightedErr / totalRPS
	}

	return []Stat{
		{ID: "total_rps", Title: "Total requests", Value: opt(totalRPS, haveRPS), Unit: "reqps"},
		{ID: "error_pct", Title: "Error rate (all services)", Value: opt(errPct, haveRPS), Unit: "percent"},
		{ID: "worst_p99", Title: "Worst p99 latency", Value: opt(worstP99, haveP99), Unit: "ms", Subtitle: worstSvc},
		{ID: "active_alerts", Title: "Alerts firing", Value: opt(float64(firing), true), Unit: "short", Subtitle: fmt.Sprintf("%d pending", pending)},
		{ID: "cpu", Title: "Host CPU", Value: opt(cpu, okC), Unit: "percent"},
		{ID: "memory", Title: "Host memory", Value: opt(mem, okM), Unit: "percent"},
	}
}

// statStatus colors a stat by its displayed value.
func statStatus(id string, v *float64) string {
	if v == nil {
		return "nodata"
	}
	bands := map[string][2]float64{ // [warning at, critical at]
		"error_pct":     {1, 2},
		"worst_p99":     {800, 1200},
		"active_alerts": {1, 1},
		"cpu":           {70, 85},
		"memory":        {80, 90},
	}
	t, ok := bands[id]
	switch {
	case !ok:
		return "neutral"
	case *v >= t[1]:
		return "critical"
	case *v >= t[0]:
		return "warning"
	}
	return "ok"
}

// applyAlertFaults overrides the reported current state of alerts. History
// (timeline and panel bands) is left as evaluated, like a stale state cache.
func (b *Builder) applyAlertFaults(v *View) {
	for _, f := range b.faults() {
		if f.Type != config.FaultAlertState {
			continue
		}
		for i := range v.Alerts {
			a := &v.Alerts[i]
			if a.Name != f.Alert {
				continue
			}
			a.State = f.State
			if f.Value != nil {
				val := *f.Value
				a.Value = &val
			}
			switch f.State {
			case string(alerting.Pending), string(alerting.Firing):
				if f.ActiveSince != nil {
					t := f.ActiveSince.UnixMilli()
					a.ActiveSince = &t
				} else if a.ActiveSince == nil {
					t := a.LastEval
					a.ActiveSince = &t
				}
			default:
				a.ActiveSince = nil
			}
		}
	}
}

func (b *Builder) applyViewFaults(v *View) {
	for _, f := range b.faults() {
		switch f.Type {
		case config.FaultDisplayThreshold, config.FaultUnit:
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel {
						continue
					}
					if f.Type == config.FaultUnit {
						p.Unit = f.Unit
					} else if p.Threshold != nil {
						p.Threshold.Value = *f.Value
					}
				}
			}
		case config.FaultStatValue:
			for i := range v.Stats {
				if v.Stats[i].ID == f.Stat {
					val := *f.Value
					v.Stats[i].Value = &val
				}
			}
		case config.FaultTableJoin:
			b.joinFault(v, f)
		case config.FaultRightAxisLabels, config.FaultSeriesSwap:
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel {
						continue
					}
					if f.Type == config.FaultRightAxisLabels {
						p.RightLabelScale = *f.Value
						continue
					}
					var pair []*Line
					for li := range p.Series {
						if p.Series[li].Name == f.Series[0] || p.Series[li].Name == f.Series[1] {
							pair = append(pair, &p.Series[li])
						}
					}
					if len(pair) == 2 {
						pair[0].Points, pair[1].Points = pair[1].Points, pair[0].Points
					}
				}
			}
		case config.FaultTimeShift:
			from, now := time.UnixMilli(v.From).UTC(), time.UnixMilli(v.Now).UTC()
			step := time.Duration(v.Step) * time.Millisecond
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel {
						continue
					}
					for li := range p.Series {
						l := &p.Series[li]
						if !contains(f.Series, l.Name) {
							continue
						}
						pts, err := b.gen.Range(config.SeriesID(l.Name, config.P99Latency), from.Add(-f.Offset), now.Add(-f.Offset), step)
						if err != nil {
							continue
						}
						for k := range pts {
							pts[k].T += f.Offset.Milliseconds()
						}
						l.Points = pts // calcs stay on the unshifted data
					}
				}
			}
		case config.FaultAxisRange:
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel || p.From == 0 {
						continue
					}
					// Points keep their order and spacing but are placed
					// across the dashboard's range, not the panel's.
					scale := float64(v.Now-v.From) / float64(v.Now-p.From)
					for li := range p.Series {
						for k := range p.Series[li].Points {
							pt := &p.Series[li].Points[k]
							pt.T = v.From + int64(float64(pt.T-p.From)*scale)
						}
					}
					// The header loses its "Last 20m" badge with the axis.
					p.From, p.TimeOverride = 0, ""
				}
			}
		case config.FaultStaleCache:
			stale := map[int64]*float64{}
			for _, pv := range f.Points {
				stale[pv.At.UnixMilli()] = pv.Value
			}
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel {
						continue
					}
					for li := range p.Series {
						if p.Series[li].Name != f.Series[0] {
							continue
						}
						for k, pt := range p.Series[li].Points {
							if val, ok := stale[pt.T]; ok {
								p.Series[li].Points[k].V = val
							}
						}
					}
				}
			}
		case config.FaultReverseTime:
			for ri := range v.Rows {
				for pi := range v.Rows[ri].Panels {
					p := &v.Rows[ri].Panels[pi]
					if p.ID != f.Panel {
						continue
					}
					reverseValues(p.Points)
					for li := range p.Series {
						reverseValues(p.Series[li].Points)
					}
				}
			}
		}
	}
}

// joinFault recomputes one service's error rate in the services table as its
// errors/s divided by another service's request rate.
func (b *Builder) joinFault(v *View, f config.Fault) {
	cell := func(service, metric string) *float64 {
		for _, row := range v.Services {
			if row.Name != service {
				continue
			}
			for _, c := range row.Cells {
				if c.Metric == metric {
					return c.Value
				}
			}
		}
		return nil
	}
	rps, errPct, otherRPS := cell(f.Service, config.RequestRate), cell(f.Service, config.ErrorRate), cell(f.With, config.RequestRate)
	if rps == nil || errPct == nil || otherRPS == nil || *otherRPS == 0 {
		return
	}
	wrong := math.Round(*rps**errPct / *otherRPS * 1e4) / 1e4
	for ri := range v.Services {
		if v.Services[ri].Name != f.Service {
			continue
		}
		for ci := range v.Services[ri].Cells {
			if v.Services[ri].Cells[ci].Metric == config.ErrorRate {
				v.Services[ri].Cells[ci].Value = &wrong
			}
		}
	}
}

// reverseValues mirrors a series in time: timestamps stay ascending, values
// are drawn right to left. Legend calcs were taken before this and stay true.
func reverseValues(pts []metrics.Point) {
	for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
		pts[i].V, pts[j].V = pts[j].V, pts[i].V
	}
}

func (b *Builder) faults() []config.Fault {
	if b.cfg.Scenario == nil {
		return nil
	}
	return b.cfg.Scenario.Faults
}

func metricTitle(metric string) string {
	switch metric {
	case config.RequestRate:
		return "Request rate"
	case config.ErrorRate:
		return "Error rate"
	case config.P99Latency:
		return "p99 latency"
	case config.CPU:
		return "CPU usage"
	case config.Memory:
		return "Memory usage"
	}
	return metric
}

// fmtDuration prints durations the way rule authors write them: 5m, 1h30m, 0s.
func fmtDuration(d time.Duration) string {
	if d == 0 {
		return "0s"
	}
	out := ""
	if h := d / time.Hour; h > 0 {
		out += fmt.Sprintf("%dh", h)
		d -= h * time.Hour
	}
	if m := d / time.Minute; m > 0 {
		out += fmt.Sprintf("%dm", m)
		d -= m * time.Minute
	}
	if s := d / time.Second; s > 0 {
		out += fmt.Sprintf("%ds", s)
	}
	return out
}
