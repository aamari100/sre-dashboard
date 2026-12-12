// Package metrics generates deterministic mock time series. Every value is a
// pure function of (seed, series, timestamp), so repeated requests and
// restarts see identical data. A Prometheus-backed source can replace the
// generator later behind the same methods.
package metrics

import (
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"math"
	"time"

	"sredashboard/internal/config"
)

// Point is one sample. V is nil where the series has no data.
type Point struct {
	T int64    `json:"t"` // unix milliseconds
	V *float64 `json:"v"`
}

type SeriesInfo struct {
	ID      string `json:"id"`
	Service string `json:"service"`
	Metric  string `json:"metric"`
	Unit    string `json:"unit"`
}

const (
	day       = 24 * time.Hour
	noiseKnot = 2 * time.Minute // spacing of the smooth noise component
)

type Generator struct {
	seed       int64
	resolution time.Duration
	noiseScale float64
	waveScale  float64
	order      []string
	series     map[string]*series
}

type series struct {
	info      SeriesInfo
	signal    config.Signal
	phase     float64 // radians; shared by a service's metrics so they move together
	incidents []config.Incident
	gaps      []config.Gap
	points    []config.PointValue
	linear    bool // interpolate between points instead of holding each value
}

// New builds a generator from the config. If a scenario is attached, its
// seed, incidents, gaps and points replace the config's own.
func New(cfg *config.Config) *Generator {
	g := &Generator{
		seed:       cfg.Metrics.Seed,
		resolution: cfg.Metrics.Resolution,
		noiseScale: 1,
		waveScale:  1,
		series:     map[string]*series{},
	}
	incidents, gaps := cfg.Metrics.Incidents, cfg.Metrics.Gaps
	var points []config.PointSeries
	if sc := cfg.Scenario; sc != nil {
		if sc.Seed != nil {
			g.seed = *sc.Seed
		}
		if sc.Noise != nil {
			g.noiseScale = *sc.Noise
		}
		if sc.Wave != nil {
			g.waveScale = *sc.Wave
		}
		incidents, gaps, points = sc.Incidents, sc.Gaps, sc.Points
	}

	add := func(service, metric string, sig config.Signal) {
		id := config.SeriesID(service, metric)
		g.order = append(g.order, id)
		g.series[id] = &series{
			info:   SeriesInfo{ID: id, Service: service, Metric: metric, Unit: config.Unit(metric)},
			signal: sig,
			phase:  2 * math.Pi * g.unit(service, 0),
		}
	}
	for _, s := range cfg.Metrics.Services {
		add(s.Name, config.RequestRate, s.RequestRate)
		add(s.Name, config.ErrorRate, s.ErrorRate)
		add(s.Name, config.P99Latency, s.P99Latency)
	}
	add(config.HostService, config.CPU, cfg.Metrics.Host.CPU)
	add(config.HostService, config.Memory, cfg.Metrics.Host.Memory)

	for _, inc := range incidents {
		g.series[inc.Series].incidents = append(g.series[inc.Series].incidents, inc)
	}
	for _, gap := range gaps {
		g.series[gap.Series].gaps = append(g.series[gap.Series].gaps, gap)
	}
	for _, ps := range points {
		g.series[ps.Series].points = append(g.series[ps.Series].points, ps.Values...)
		if ps.Interpolate == "linear" {
			g.series[ps.Series].linear = true
		}
	}
	return g
}

func (g *Generator) Resolution() time.Duration { return g.resolution }

func (g *Generator) Series() []SeriesInfo {
	out := make([]SeriesInfo, 0, len(g.order))
	for _, id := range g.order {
		out = append(out, g.series[id].info)
	}
	return out
}

func (g *Generator) Info(id string) (SeriesInfo, bool) {
	s, ok := g.series[id]
	if !ok {
		return SeriesInfo{}, false
	}
	return s.info, true
}

// Value returns the sample at t, truncated to the base resolution. ok is
// false inside a gap or for an unknown series.
func (g *Generator) Value(id string, t time.Time) (v float64, ok bool) {
	s, found := g.series[id]
	if !found {
		return 0, false
	}
	t = t.Truncate(g.resolution)
	for _, gap := range s.gaps {
		if _, _, in := gap.Contains(t); in {
			return 0, false
		}
	}
	if pinned, ok := pointValue(s.points, t, s.linear); ok {
		return round(pinned), true
	}

	sig := s.signal
	v = sig.Base
	v += g.waveScale * sig.Wave * math.Sin(2*math.Pi*float64(t.UnixNano()%int64(day))/float64(day)+s.phase)
	v += g.noiseScale * sig.Noise * g.noise(s.info.ID, t)
	for _, inc := range s.incidents {
		if elapsed, length, in := inc.Contains(t); in {
			v += inc.Peak * bump(elapsed, length, inc.Ramp)
		}
	}
	v = math.Max(0, v)
	if s.info.Unit == "percent" {
		v = math.Min(100, v)
	}
	return round(v), true
}

// Range samples a series on a step-aligned grid from..to, plus a final point
// at `to` (truncated to resolution) so the last point is always the latest.
func (g *Generator) Range(id string, from, to time.Time, step time.Duration) ([]Point, error) {
	if _, ok := g.series[id]; !ok {
		return nil, fmt.Errorf("unknown series %q", id)
	}
	if step < g.resolution {
		step = g.resolution
	}
	to = to.Truncate(g.resolution)
	start := from.Truncate(step)
	if start.Before(from) {
		start = start.Add(step)
	}
	var pts []Point
	for t := start; !t.After(to); t = t.Add(step) {
		pts = append(pts, g.point(id, t))
	}
	if len(pts) == 0 || pts[len(pts)-1].T != to.UnixMilli() {
		pts = append(pts, g.point(id, to))
	}
	return pts, nil
}

func (g *Generator) point(id string, t time.Time) Point {
	p := Point{T: t.UnixMilli()}
	if v, ok := g.Value(id, t); ok {
		p.V = &v
	}
	return p
}

// pointValue finds the pinned value in effect at t, if any. With linear set,
// it interpolates toward the next point when both ends have values.
func pointValue(points []config.PointValue, t time.Time, linear bool) (float64, bool) {
	i := -1
	for j := range points {
		if points[j].At.After(t) {
			break
		}
		i = j
	}
	if i < 0 || points[i].Value == nil {
		return 0, false
	}
	v := *points[i].Value
	if linear && i+1 < len(points) && points[i+1].Value != nil {
		a, b := points[i].At.Time, points[i+1].At.Time
		frac := float64(t.Sub(a)) / float64(b.Sub(a))
		v += frac * (*points[i+1].Value - v)
	}
	return v, true
}

// bump is 0..1: a smoothstep ramp up, a plateau, and a ramp down.
func bump(elapsed, length, ramp time.Duration) float64 {
	if ramp > length/2 {
		ramp = length / 2
	}
	s := 1.0
	switch {
	case ramp <= 0:
	case elapsed < ramp:
		s = float64(elapsed) / float64(ramp)
	case elapsed > length-ramp:
		s = float64(length-elapsed) / float64(ramp)
	}
	return s * s * (3 - 2*s)
}

// noise is a deterministic value in [-1, 1]: mostly a smooth curve through
// random knots, with a little per-sample jitter on top.
func (g *Generator) noise(id string, t time.Time) float64 {
	k := t.UnixNano() / int64(noiseKnot)
	frac := float64(t.UnixNano()%int64(noiseKnot)) / float64(noiseKnot)
	a, b := 2*g.unit(id, k)-1, 2*g.unit(id, k+1)-1
	w := (1 - math.Cos(math.Pi*frac)) / 2
	smooth := a*(1-w) + b*w
	jitter := 2*g.unit(id+"#jitter", t.Unix()) - 1
	return 0.75*smooth + 0.25*jitter
}

// unit hashes (seed, key, n) to a uniform value in [0, 1).
func (g *Generator) unit(key string, n int64) float64 {
	h := fnv.New64a()
	var buf [8]byte
	binary.LittleEndian.PutUint64(buf[:], uint64(g.seed))
	h.Write(buf[:])
	h.Write([]byte(key))
	binary.LittleEndian.PutUint64(buf[:], uint64(n))
	h.Write(buf[:])
	x := h.Sum64()
	// splitmix finalizer: FNV alone is weak in the low bits for nearby n.
	x ^= x >> 30
	x *= 0xbf58476d1ce4e5b9
	x ^= x >> 27
	x *= 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) / (1 << 53)
}

func round(v float64) float64 { return math.Round(v*1e4) / 1e4 }
