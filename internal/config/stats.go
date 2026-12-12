package config

import (
	"fmt"
	"time"
)

// StatSpec defines one overview stat card. At each sample time the metric is
// aggregated across services (or taken from one service), then the reducer
// runs over the card's time window.
type StatSpec struct {
	ID        string        `yaml:"id"`
	Title     string        `yaml:"title"`
	Metric    string        `yaml:"metric"`    // request_rate | error_rate | p99_latency | cpu | memory
	Service   string        `yaml:"service"`   // one service; empty means all services
	Aggregate string        `yaml:"aggregate"` // across services: sum | max (default sum)
	Reducer   string        `yaml:"reducer"`   // over time: last | max | min | avg (default last)
	Time      time.Duration `yaml:"time"`      // relative time override; 0 uses the dashboard range
}

// defaultStatIDs are the built-in cards used when the config has no stats.
var defaultStatIDs = []string{"total_rps", "error_pct", "worst_p99", "active_alerts", "cpu", "memory"}

// StatIDs returns the IDs of the stat cards this config shows.
func (c *Config) StatIDs() []string {
	if len(c.Stats) == 0 {
		return defaultStatIDs
	}
	ids := make([]string, len(c.Stats))
	for i, s := range c.Stats {
		ids[i] = s.ID
	}
	return ids
}

func (c *Config) statSpec(id string) (StatSpec, bool) {
	for _, s := range c.Stats {
		if s.ID == id {
			return s, true
		}
	}
	return StatSpec{}, false
}

func (c *Config) defaultStats() {
	for i := range c.Stats {
		if c.Stats[i].Aggregate == "" {
			c.Stats[i].Aggregate = "sum"
		}
		if c.Stats[i].Reducer == "" {
			c.Stats[i].Reducer = "last"
		}
	}
}

func (c *Config) validateStats(services map[string]bool) []error {
	var errs []error
	add := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	seen := map[string]bool{}
	for i, s := range c.Stats {
		switch {
		case s.ID == "":
			add("stats[%d]: id is required", i)
		case seen[s.ID]:
			add("stats[%d]: duplicate id %q", i, s.ID)
		}
		seen[s.ID] = true
		host := s.Metric == CPU || s.Metric == Memory
		if !contains(ServiceMetrics, s.Metric) && !host {
			add("stats %q: unknown metric %q", s.ID, s.Metric)
		}
		if s.Service != "" && !services[s.Service] && !(host && s.Service == HostService) {
			add("stats %q: unknown service %q", s.ID, s.Service)
		}
		if s.Aggregate != "sum" && s.Aggregate != "max" {
			add("stats %q: aggregate must be sum or max", s.ID)
		}
		switch s.Reducer {
		case "last", "max", "min", "avg":
		default:
			add("stats %q: reducer must be last, max, min or avg", s.ID)
		}
		if s.Time < 0 {
			add("stats %q: time must not be negative", s.ID)
		}
	}
	return errs
}
