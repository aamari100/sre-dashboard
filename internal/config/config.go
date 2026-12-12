// Package config loads and validates the dashboard's YAML configuration and
// scenario files.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
	_ "time/tzdata" // scenario timezones load on machines without a zoneinfo database

	"gopkg.in/yaml.v3"
)

// Metric kinds. Service metrics are RED; host metrics are overview-only.
const (
	RequestRate = "request_rate"
	ErrorRate   = "error_rate"
	P99Latency  = "p99_latency"
	CPU         = "cpu"
	Memory      = "memory"

	// HostService is the pseudo-service that owns host metrics, so host series
	// are addressed as "host/cpu" and "host/memory".
	HostService = "host"
)

// ServiceMetrics lists the RED metrics every service has, in display order.
var ServiceMetrics = []string{RequestRate, ErrorRate, P99Latency}

// HostMetrics lists the host metrics, in display order.
var HostMetrics = []string{CPU, Memory}

// Unit returns the canonical display unit for a metric kind.
func Unit(metric string) string {
	switch metric {
	case RequestRate:
		return "reqps"
	case ErrorRate, CPU, Memory:
		return "percent"
	case P99Latency:
		return "ms"
	}
	return "short"
}

// SeriesID joins a service and metric into the ID used across config and API.
func SeriesID(service, metric string) string { return service + "/" + metric }

// SplitSeriesID is the inverse of SeriesID.
func SplitSeriesID(id string) (service, metric string, ok bool) {
	return strings.Cut(id, "/")
}

type Config struct {
	Environment string   `yaml:"environment"`
	Server      Server   `yaml:"server"`
	Metrics     Metrics  `yaml:"metrics"`
	Alerting    Alerting `yaml:"alerting"`
	Alerts      []Rule   `yaml:"alerts"`
	// Stats replaces the built-in overview stat cards when set.
	Stats    []StatSpec `yaml:"stats"`
	Scenario *Scenario  `yaml:"scenario"`
}

type Server struct {
	Addr      string `yaml:"addr"`
	StaticDir string `yaml:"static_dir"`
}

type Metrics struct {
	Seed       int64         `yaml:"seed"`
	Resolution time.Duration `yaml:"resolution"` // base sample interval
	Host       HostSignals   `yaml:"host"`
	Services   []Service     `yaml:"services"`
	Incidents  []Incident    `yaml:"incidents"`
	Gaps       []Gap         `yaml:"gaps"`
}

type HostSignals struct {
	CPU    Signal `yaml:"cpu"`
	Memory Signal `yaml:"memory"`
}

type Service struct {
	Name        string `yaml:"name"`
	RequestRate Signal `yaml:"request_rate"`
	ErrorRate   Signal `yaml:"error_rate"`
	P99Latency  Signal `yaml:"p99_latency"`
}

// Signal is the steady-state shape of a series: base + wave*sin(daily) + noise.
type Signal struct {
	Base  float64 `yaml:"base"`
	Wave  float64 `yaml:"wave"`
	Noise float64 `yaml:"noise"`
}

// Window is a time window, either absolute (start/end) or recurring
// (every/offset/duration, measured from the Unix epoch so it is a pure
// function of the timestamp).
type Window struct {
	Start    *Time         `yaml:"start"`
	End      *Time         `yaml:"end"`
	Every    time.Duration `yaml:"every"`
	Offset   time.Duration `yaml:"offset"`
	Duration time.Duration `yaml:"duration"`
}

// Incident adds a ramped bump of Peak to a series during its window.
type Incident struct {
	Series string `yaml:"series"`
	Window `yaml:",inline"`
	Peak   float64       `yaml:"peak"`
	Ramp   time.Duration `yaml:"ramp"`
}

// Gap removes all data from a series during its window.
type Gap struct {
	Series string `yaml:"series"`
	Window `yaml:",inline"`
}

// PointSeries pins a series to explicit values. By default each value holds
// until the next one (piecewise-constant); with interpolate: linear the series
// moves in a straight line between consecutive values. A null value hands the
// series back to the generator.
type PointSeries struct {
	Series      string       `yaml:"series"`
	Interpolate string       `yaml:"interpolate"` // "" or "step" | "linear"
	Values      []PointValue `yaml:"values"`
}

type PointValue struct {
	At    Time     `yaml:"at"`
	Value *float64 `yaml:"value"`
}

type Alerting struct {
	Interval time.Duration `yaml:"interval"`
	Group    string        `yaml:"group"` // rule group name shown on the alert table
}

type Rule struct {
	Name        string        `yaml:"name"`
	Service     string        `yaml:"service"`
	Metric      string        `yaml:"metric"`
	Op          string        `yaml:"op"` // > >= < <=
	Threshold   float64       `yaml:"threshold"`
	For         time.Duration `yaml:"for"`
	Reducer     string        `yaml:"reducer"` // last | avg | max | min
	Window      time.Duration `yaml:"window"`
	Severity    string        `yaml:"severity"`      // critical | warning
	NoDataState string        `yaml:"no_data_state"` // normal | nodata | alerting
	Summary     string        `yaml:"summary"`
	// Expr is the PromQL shown on the alert table; display only (the rule
	// fields above are what is evaluated).
	Expr string `yaml:"expr"`
}

func (r Rule) Series() string { return SeriesID(r.Service, r.Metric) }

// Time is an RFC3339 timestamp in YAML, quoted or not.
type Time struct{ time.Time }

func (t *Time) UnmarshalYAML(n *yaml.Node) error {
	parsed, err := time.Parse(time.RFC3339, n.Value)
	if err != nil {
		return fmt.Errorf("line %d: %q is not an RFC3339 time", n.Line, n.Value)
	}
	t.Time = parsed
	return nil
}

func Load(path string) (*Config, error) {
	var c Config
	if err := decodeFile(path, &c); err != nil {
		return nil, err
	}
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return nil, fmt.Errorf("invalid %s: %w", path, err)
	}
	return &c, nil
}

// LoadScenario reads a standalone scenario file and attaches it to c,
// replacing any scenario block from the config itself.
func (c *Config) LoadScenario(path string) error {
	var s Scenario
	if err := decodeFile(path, &s); err != nil {
		return err
	}
	c.Scenario = &s
	c.applyDefaults()
	if err := c.Validate(); err != nil {
		return fmt.Errorf("invalid scenario %s: %w", path, err)
	}
	return nil
}

func decodeFile(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func (c *Config) applyDefaults() {
	if c.Environment == "" {
		c.Environment = "production"
	}
	if c.Server.Addr == "" {
		c.Server.Addr = ":8080"
	}
	if c.Metrics.Resolution == 0 {
		c.Metrics.Resolution = 15 * time.Second
	}
	if c.Alerting.Interval == 0 {
		c.Alerting.Interval = time.Minute
	}
	for i := range c.Alerts {
		r := &c.Alerts[i]
		if r.Reducer == "" {
			r.Reducer = "last"
		}
		if r.Severity == "" {
			r.Severity = "warning"
		}
		if r.NoDataState == "" {
			r.NoDataState = "nodata"
		}
	}
	c.defaultStats()
	defaultRamps(c.Metrics.Incidents)
	if c.Scenario != nil {
		defaultRamps(c.Scenario.Incidents)
	}
}

func defaultRamps(incs []Incident) {
	for i := range incs {
		if incs[i].Ramp == 0 {
			incs[i].Ramp = 3 * time.Minute
		}
	}
}

// SeriesIDs returns every series the config defines, in display order:
// each service's RED metrics, then host metrics.
func (c *Config) SeriesIDs() []string {
	var ids []string
	for _, s := range c.Metrics.Services {
		for _, m := range ServiceMetrics {
			ids = append(ids, SeriesID(s.Name, m))
		}
	}
	for _, m := range HostMetrics {
		ids = append(ids, SeriesID(HostService, m))
	}
	return ids
}

func (c *Config) Validate() error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }

	if c.Metrics.Resolution < time.Second {
		add("metrics.resolution must be at least 1s")
	}
	if c.Alerting.Interval < c.Metrics.Resolution || c.Alerting.Interval%c.Metrics.Resolution != 0 {
		add("alerting.interval must be a multiple of metrics.resolution")
	}
	if len(c.Metrics.Services) == 0 {
		add("metrics.services must not be empty")
	}

	known := map[string]bool{}
	for _, id := range c.SeriesIDs() {
		known[id] = true
	}
	seen := map[string]bool{}
	for _, s := range c.Metrics.Services {
		switch {
		case s.Name == "":
			add("service name is required")
		case s.Name == HostService:
			add("service name %q is reserved", HostService)
		case strings.Contains(s.Name, "/"):
			add("service name %q must not contain /", s.Name)
		case seen[s.Name]:
			add("duplicate service %q", s.Name)
		}
		seen[s.Name] = true
	}

	errs = append(errs, validateWindows("metrics", c.Metrics.Incidents, c.Metrics.Gaps, known)...)
	errs = append(errs, c.validateStats(seen)...)

	names := map[string]bool{}
	for _, r := range c.Alerts {
		if r.Name == "" {
			add("alert name is required")
		} else if names[r.Name] {
			add("duplicate alert %q", r.Name)
		}
		names[r.Name] = true
		if !known[r.Series()] {
			add("alert %q: unknown series %q", r.Name, r.Series())
		}
		switch r.Op {
		case ">", ">=", "<", "<=":
		default:
			add("alert %q: op must be one of > >= < <=", r.Name)
		}
		switch r.Reducer {
		case "last", "avg", "max", "min":
		default:
			add("alert %q: reducer must be last, avg, max or min", r.Name)
		}
		switch r.Severity {
		case "critical", "warning":
		default:
			add("alert %q: severity must be critical or warning", r.Name)
		}
		switch r.NoDataState {
		case "normal", "nodata", "alerting":
		default:
			add("alert %q: no_data_state must be normal, nodata or alerting", r.Name)
		}
		if r.For < 0 || r.Window < 0 {
			add("alert %q: for and window must not be negative", r.Name)
		}
		if r.For%c.Alerting.Interval != 0 {
			add("alert %q: for must be a multiple of alerting.interval (%s)", r.Name, c.Alerting.Interval)
		}
	}

	if c.Scenario != nil {
		errs = append(errs, c.Scenario.validate(c, known, names)...)
	}
	return errors.Join(errs...)
}

func validateWindows(where string, incs []Incident, gaps []Gap, known map[string]bool) []error {
	var errs []error
	for i, inc := range incs {
		if !known[inc.Series] {
			errs = append(errs, fmt.Errorf("%s.incidents[%d]: unknown series %q", where, i, inc.Series))
		}
		if err := inc.Window.validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s.incidents[%d]: %w", where, i, err))
		}
		if inc.Ramp < 0 {
			errs = append(errs, fmt.Errorf("%s.incidents[%d]: ramp must not be negative", where, i))
		}
	}
	for i, g := range gaps {
		if !known[g.Series] {
			errs = append(errs, fmt.Errorf("%s.gaps[%d]: unknown series %q", where, i, g.Series))
		}
		if err := g.Window.validate(); err != nil {
			errs = append(errs, fmt.Errorf("%s.gaps[%d]: %w", where, i, err))
		}
	}
	return errs
}

func (w Window) validate() error {
	absolute := w.Start != nil || w.End != nil
	recurring := w.Every != 0 || w.Duration != 0
	switch {
	case absolute && recurring:
		return errors.New("use either start/end or every/duration, not both")
	case absolute:
		if w.Start == nil || w.End == nil || !w.End.After(w.Start.Time) {
			return errors.New("start and end are both required and end must be after start")
		}
	case recurring:
		if w.Every <= 0 || w.Duration <= 0 || w.Duration > w.Every {
			return errors.New("every and duration must be positive, with duration <= every")
		}
	default:
		return errors.New("a window needs start/end or every/duration")
	}
	return nil
}

// Contains reports whether t falls inside the window, and how far into it.
func (w Window) Contains(t time.Time) (elapsed, length time.Duration, ok bool) {
	if w.Start != nil {
		if t.Before(w.Start.Time) || !t.Before(w.End.Time) {
			return 0, 0, false
		}
		return t.Sub(w.Start.Time), w.End.Sub(w.Start.Time), true
	}
	phase := time.Duration(t.UnixNano()) - w.Offset
	phase %= w.Every
	if phase < 0 {
		phase += w.Every
	}
	if phase >= w.Duration {
		return 0, 0, false
	}
	return phase, w.Duration, true
}
