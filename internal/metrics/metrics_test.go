package metrics

import (
	"testing"
	"time"

	"sredashboard/internal/config"
)

var t0 = time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)

func testConfig() *config.Config {
	return &config.Config{
		Metrics: config.Metrics{
			Seed:       42,
			Resolution: 15 * time.Second,
			Host: config.HostSignals{
				CPU:    config.Signal{Base: 40, Wave: 10, Noise: 3},
				Memory: config.Signal{Base: 60, Wave: 3, Noise: 1},
			},
			Services: []config.Service{{
				Name:        "checkout",
				RequestRate: config.Signal{Base: 800, Wave: 200, Noise: 30},
				ErrorRate:   config.Signal{Base: 0.3, Wave: 0.1, Noise: 0.05},
				P99Latency:  config.Signal{Base: 250, Wave: 40, Noise: 15},
			}},
		},
	}
}

func ptr[T any](v T) *T { return &v }

func TestDeterministic(t *testing.T) {
	a, b := New(testConfig()), New(testConfig())
	for i := 0; i < 500; i++ {
		ts := t0.Add(time.Duration(i) * 17 * time.Second)
		for _, id := range testConfig().SeriesIDs() {
			va, _ := a.Value(id, ts)
			vb, _ := b.Value(id, ts)
			if va != vb {
				t.Fatalf("%s at %s: %v != %v", id, ts, va, vb)
			}
		}
	}
}

func TestSeedChangesNoise(t *testing.T) {
	cfg := testConfig()
	a := New(cfg)
	cfg.Metrics.Seed = 7
	b := New(cfg)
	same := 0
	for i := 0; i < 100; i++ {
		ts := t0.Add(time.Duration(i) * time.Minute)
		va, _ := a.Value("checkout/p99_latency", ts)
		vb, _ := b.Value("checkout/p99_latency", ts)
		if va == vb {
			same++
		}
	}
	if same > 5 {
		t.Fatalf("%d of 100 samples identical across seeds", same)
	}
}

func TestValueTruncatesToResolution(t *testing.T) {
	g := New(testConfig())
	a, _ := g.Value("host/cpu", t0)
	b, _ := g.Value("host/cpu", t0.Add(14*time.Second))
	if a != b {
		t.Fatalf("samples within one resolution bucket differ: %v vs %v", a, b)
	}
}

func TestStaysWithinBand(t *testing.T) {
	g := New(testConfig())
	for i := 0; i < 24*60; i++ {
		v, _ := g.Value("checkout/p99_latency", t0.Add(time.Duration(i)*time.Minute))
		if v < 250-40-15 || v > 250+40+15 {
			t.Fatalf("value %v outside base±wave±noise", v)
		}
	}
}

func TestIncidentRampsAndAdds(t *testing.T) {
	cfg := testConfig()
	base := New(cfg)
	start, end := t0, t0.Add(20*time.Minute)
	cfg.Metrics.Incidents = []config.Incident{{
		Series: "checkout/error_rate",
		Window: config.Window{Start: &config.Time{Time: start}, End: &config.Time{Time: end}},
		Peak:   5,
		Ramp:   5 * time.Minute,
	}}
	g := New(cfg)

	diff := func(ts time.Time) float64 {
		a, _ := base.Value("checkout/error_rate", ts)
		b, _ := g.Value("checkout/error_rate", ts)
		return b - a
	}
	cases := []struct {
		at   time.Time
		want float64
	}{
		{start.Add(-time.Minute), 0},
		{start, 0},
		{start.Add(150 * time.Second), 2.5}, // halfway up the ramp
		{start.Add(10 * time.Minute), 5},    // plateau
		{end, 0},                            // end is exclusive
	}
	for _, c := range cases {
		if got := diff(c.at); got < c.want-1e-3 || got > c.want+1e-3 {
			t.Errorf("at %s: incident adds %v, want %v", c.at.Sub(start), got, c.want)
		}
	}
}

func TestRecurringWindow(t *testing.T) {
	w := config.Window{Every: time.Hour, Offset: 10 * time.Minute, Duration: 5 * time.Minute}
	cases := map[time.Duration]bool{
		9 * time.Minute:  false,
		10 * time.Minute: true,
		14 * time.Minute: true,
		15 * time.Minute: false,
		70 * time.Minute: true,
	}
	for off, want := range cases {
		if _, _, got := w.Contains(t0.Add(off)); got != want {
			t.Errorf("t0+%s: in window = %v, want %v", off, got, want)
		}
	}
}

func TestGapsAndPoints(t *testing.T) {
	cfg := testConfig()
	cfg.Scenario = &config.Scenario{
		Gaps: []config.Gap{{
			Series: "checkout/p99_latency",
			Window: config.Window{Start: &config.Time{Time: t0}, End: &config.Time{Time: t0.Add(5 * time.Minute)}},
		}},
		Points: []config.PointSeries{{
			Series: "checkout/error_rate",
			Values: []config.PointValue{
				{At: config.Time{Time: t0}, Value: ptr(2.0)},
				{At: config.Time{Time: t0.Add(3 * time.Minute)}, Value: ptr(4.5)},
				{At: config.Time{Time: t0.Add(6 * time.Minute)}, Value: nil},
			},
		}},
	}
	g := New(cfg)

	if _, ok := g.Value("checkout/p99_latency", t0.Add(2*time.Minute)); ok {
		t.Error("expected no data inside gap")
	}
	if _, ok := g.Value("checkout/p99_latency", t0.Add(5*time.Minute)); !ok {
		t.Error("expected data after gap end")
	}

	want := map[time.Duration]float64{0: 2, 2*time.Minute + 45*time.Second: 2, 3 * time.Minute: 4.5, 5 * time.Minute: 4.5}
	for off, w := range want {
		if v, _ := g.Value("checkout/error_rate", t0.Add(off)); v != w {
			t.Errorf("t0+%s: %v, want %v", off, v, w)
		}
	}
	if v, _ := g.Value("checkout/error_rate", t0.Add(7*time.Minute)); v == 4.5 || v == 2 {
		t.Errorf("after a null point the generator should take over, got pinned %v", v)
	}
}

func TestRangeGridAndLatest(t *testing.T) {
	g := New(testConfig())
	now := t0.Add(2*time.Minute + 30*time.Second)
	pts, err := g.Range("host/memory", now.Add(-10*time.Minute), now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	// Grid points 11:53..12:02 (10) plus the latest at 12:02:30.
	if len(pts) != 11 {
		t.Fatalf("got %d points, want 11", len(pts))
	}
	last := pts[len(pts)-1]
	latest, _ := g.Value("host/memory", now)
	if last.T != now.UnixMilli() || *last.V != latest {
		t.Fatalf("last point %v/%v, want %v/%v", last.T, *last.V, now.UnixMilli(), latest)
	}
	for i := 0; i < len(pts)-1; i++ {
		if pts[i].T%time.Minute.Milliseconds() != 0 {
			t.Fatalf("point %d at %d not aligned to step", i, pts[i].T)
		}
	}
}
