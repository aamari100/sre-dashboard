package server

import (
	"bytes"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sredashboard/internal/alerting"
	"sredashboard/internal/config"
	"sredashboard/internal/dashboard"
	"sredashboard/internal/metrics"
)

var clock = time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC)

func setup(t *testing.T, scenario string) (*httptest.Server, *dashboard.Builder) {
	t.Helper()
	cfg, err := config.Load("../../configs/demo.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if scenario != "" {
		if err := cfg.LoadScenario("../../configs/scenarios/" + scenario); err != nil {
			t.Fatal(err)
		}
	}
	gen := metrics.New(cfg)
	dash := dashboard.New(cfg, gen)
	c := clock
	ts := httptest.NewServer(New(dash, &c, gen.Resolution(), "").Handler())
	t.Cleanup(ts.Close)
	return ts, dash
}

func get(t *testing.T, url string) []byte {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d %s", url, res.StatusCode, body)
	}
	return body
}

func view(t *testing.T, ts *httptest.Server, rng string) dashboard.View {
	t.Helper()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard?range="+rng), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEveryRangeWorks(t *testing.T) {
	ts, _ := setup(t, "")
	wantStep := map[string]time.Duration{"15m": 15 * time.Second, "1h": 15 * time.Second, "6h": time.Minute, "24h": 5 * time.Minute}
	for rng, step := range wantStep {
		v := view(t, ts, rng)
		if time.Duration(v.Step)*time.Millisecond != step {
			t.Errorf("%s: step %dms, want %s", rng, v.Step, step)
		}
		for _, row := range v.Rows {
			for _, p := range row.Panels {
				if len(p.Points) > dashboard.MaxPoints || len(p.Points) < 50 {
					t.Errorf("%s %s: %d points", rng, p.ID, len(p.Points))
				}
				if last := p.Points[len(p.Points)-1]; last.T != v.Now {
					t.Errorf("%s %s: last point at %d, want now %d", rng, p.ID, last.T, v.Now)
				}
			}
		}
	}
}

func TestStatsMatchLatestPanelValues(t *testing.T) {
	ts, _ := setup(t, "")
	v := view(t, ts, "1h")
	latest := map[string]float64{}
	for _, row := range v.Rows {
		for _, p := range row.Panels {
			latest[p.ID] = *p.Points[len(p.Points)-1].V
		}
	}
	for _, s := range v.Stats {
		if s.Value == nil {
			t.Errorf("stat %s has no value", s.ID)
		}
	}
	for _, s := range v.Stats {
		if s.ID == "memory" && *s.Value != latest["host/memory"] {
			t.Errorf("memory stat %v != panel latest %v", *s.Value, latest["host/memory"])
		}
	}
}

func TestFrozenClockIsReproducible(t *testing.T) {
	ts, _ := setup(t, "checkout-incident.yaml")
	a := get(t, ts.URL+"/api/dashboard?range=1h")
	b := get(t, ts.URL+"/api/dashboard?range=1h")
	if !bytes.Equal(a, b) {
		t.Fatal("two responses with a frozen clock differ")
	}
	v := view(t, ts, "1h")
	if v.Now != clock.UnixMilli() || v.Live {
		t.Fatalf("now=%d live=%v, want frozen at %d", v.Now, v.Live, clock.UnixMilli())
	}
}

func TestScenarioAlertStates(t *testing.T) {
	ts, _ := setup(t, "checkout-incident.yaml")
	v := view(t, ts, "1h")
	want := map[string]struct {
		state string
		since time.Time
	}{
		"CheckoutHighErrorRate":   {"Firing", clock.Add(-24 * time.Minute)},
		"PaymentsSlowResponses":   {"Pending", clock.Add(-3 * time.Minute)},
		"ApiGatewayHighErrorRate": {"Normal", time.Time{}},
	}
	for _, a := range v.Alerts {
		w, ok := want[a.Name]
		if !ok {
			continue
		}
		if a.State != w.state {
			t.Errorf("%s: %s, want %s", a.Name, a.State, w.state)
		}
		if !w.since.IsZero() && (a.ActiveSince == nil || *a.ActiveSince != w.since.UnixMilli()) {
			t.Errorf("%s: activeSince %v, want %s", a.Name, a.ActiveSince, w.since)
		}
	}
}

func TestFaultsApplyOnlyToOutput(t *testing.T) {
	ts, dash := setup(t, "checkout-stale-state.yaml")

	// The evaluator still sees the truth.
	if got := dash.Evaluate(clock, time.Hour)["CheckoutHighErrorRate"].State; got != "Firing" {
		t.Fatalf("evaluator state %s, want Firing", got)
	}

	v := view(t, ts, "1h")
	for _, a := range v.Alerts {
		if a.Name != "CheckoutHighErrorRate" {
			continue
		}
		if a.State != "Normal" || a.ActiveSince != nil {
			t.Errorf("reported state %s activeSince %v, want Normal/none", a.State, a.ActiveSince)
		}
		if last := a.History[len(a.History)-1]; last.State != "Firing" {
			t.Errorf("history should stay as evaluated, ends in %s", last.State)
		}
	}
	for _, s := range v.Stats {
		if s.ID == "active_alerts" && *s.Value != 0 {
			t.Errorf("active alerts %v, want 0 (derived from reported states)", *s.Value)
		}
	}

	body := strings.ToLower(string(get(t, ts.URL+"/api/dashboard?range=1h")))
	for _, leak := range []string{"fault", "override", "scenario"} {
		if strings.Contains(body, leak) {
			t.Errorf("response mentions %q", leak)
		}
	}
}

func TestThresholdFaultLeavesRuleAlone(t *testing.T) {
	ts, _ := setup(t, "threshold-mismatch.yaml")
	v := view(t, ts, "1h")
	for _, row := range v.Rows {
		for _, p := range row.Panels {
			if p.ID == "checkout/error_rate" && p.Threshold.Value != 4 {
				t.Errorf("panel threshold %v, want 4", p.Threshold.Value)
			}
		}
	}
	for _, a := range v.Alerts {
		if a.Name == "CheckoutHighErrorRate" && (a.Threshold != 2 || a.State != "Firing") {
			t.Errorf("rule threshold %v state %s, want 2/Firing", a.Threshold, a.State)
		}
	}
}

func TestAvgWindowScenario(t *testing.T) {
	ts, dash := setup(t, "search-avg-window.yaml")

	truth := dash.Evaluate(clock, 15*time.Minute)["SearchSlowResponses"]
	if truth.State != "Pending" || !truth.ActiveSince.Equal(clock.Add(-6*time.Minute)) {
		t.Fatalf("evaluator: %s since %s, want Pending since 11:54", truth.State, truth.ActiveSince)
	}

	v := view(t, ts, "15m")
	for _, a := range v.Alerts {
		if a.Name == "SearchSlowResponses" &&
			(a.State != "Firing" || a.ActiveSince == nil || *a.ActiveSince != clock.Add(-10*time.Minute).UnixMilli()) {
			t.Errorf("reported %s since %v, want Firing since 11:50", a.State, a.ActiveSince)
		}
	}
	for _, row := range v.Rows {
		for _, p := range row.Panels {
			if len(p.Bands) != 0 {
				t.Errorf("%s has bands with hide_bands set", p.ID)
			}
		}
	}
}

func TestMinWindowScenario(t *testing.T) {
	ts, dash := setup(t, "search-min-window.yaml")

	truth := dash.Evaluate(clock, 15*time.Minute)
	want := map[string]struct {
		state string
		since time.Duration // before clock
	}{
		"SearchLowTraffic":      {"Firing", 10 * time.Minute},
		"SearchSlowResponses":   {"Pending", 6 * time.Minute},
		"CheckoutHighErrorRate": {"Firing", 24 * time.Minute},
		"PaymentsSlowResponses": {"Pending", 3 * time.Minute},
	}
	for name, w := range want {
		got := truth[name]
		if string(got.State) != w.state || !got.ActiveSince.Equal(clock.Add(-w.since)) {
			t.Errorf("evaluator %s: %s since %s, want %s since %s", name, got.State, got.ActiveSince, w.state, clock.Add(-w.since))
		}
	}

	// Only SearchLowTraffic is misreported.
	for _, a := range view(t, ts, "15m").Alerts {
		reported := a.State
		if a.Name == "SearchLowTraffic" {
			if reported != "Normal" || a.Value == nil || *a.Value < 500 {
				t.Errorf("SearchLowTraffic reported %s value %v, want Normal with a value above 500", reported, a.Value)
			}
			continue
		}
		if reported != string(truth[a.Name].State) {
			t.Errorf("%s reported %s, evaluator says %s", a.Name, reported, truth[a.Name].State)
		}
	}
}

func TestNoDataScenario(t *testing.T) {
	ts, dash := setup(t, "payments-nodata.yaml")

	truth := dash.Evaluate(clock, 15*time.Minute)
	want := map[string]struct {
		state string
		since time.Duration // before clock; 0 for none
	}{
		"PaymentsSlowResponses": {"Firing", 10 * time.Minute},
		"SearchSlowResponses":   {"Normal", 0},
		"SearchLowTraffic":      {"Firing", 10 * time.Minute},
		"CheckoutHighErrorRate": {"Firing", 24 * time.Minute},
	}
	for name, w := range want {
		got := truth[name]
		ok := string(got.State) == w.state
		if w.since > 0 {
			ok = ok && got.ActiveSince.Equal(clock.Add(-w.since))
		}
		if !ok {
			t.Errorf("evaluator %s: %s since %s, want %s", name, got.State, got.ActiveSince, w.state)
		}
	}

	v := view(t, ts, "15m")
	for _, a := range v.Alerts {
		if a.Name == "PaymentsSlowResponses" {
			if a.State != "Normal" || a.Value == nil {
				t.Errorf("payments reported %s value %v, want Normal with a value", a.State, a.Value)
			}
			continue
		}
		if a.State != string(truth[a.Name].State) {
			t.Errorf("%s reported %s, evaluator says %s", a.Name, a.State, truth[a.Name].State)
		}
	}

	lat := v.Rows[0].Panels[0]
	if lat.ID != dashboard.LatencyPanelID || len(lat.Series) != 4 {
		t.Fatalf("first panel %s with %d series, want combined latency with 4", lat.ID, len(lat.Series))
	}
	for _, row := range v.Rows[1:] {
		for _, p := range row.Panels {
			if strings.HasSuffix(p.ID, "/p99_latency") {
				t.Errorf("per-service p99 panel %s present with combined_latency", p.ID)
			}
		}
	}
}

// loadFourServices serves configs/four-services.yaml with a scenario and
// returns the default-range view.
func loadFourServices(t *testing.T, scenario string, dropFaults bool) dashboard.View {
	t.Helper()
	cfg, err := config.Load("../../configs/four-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/" + scenario); err != nil {
		t.Fatal(err)
	}
	if dropFaults {
		cfg.Scenario.Faults = nil
	}
	gen := metrics.New(cfg)
	c := clock
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	// No ?range=: the scenario's default applies.
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestReversedLatencyScenario(t *testing.T) {
	faulty := loadFourServices(t, "reversed-latency.yaml", false)
	correct := loadFourServices(t, "reversed-latency.yaml", true)

	for ri, row := range faulty.Rows {
		for pi, p := range row.Panels {
			want := correct.Rows[ri].Panels[pi]
			for li, line := range p.Series {
				truth := want.Series[li]
				n := len(line.Points)
				for i := range line.Points {
					got, orig := line.Points[i], truth.Points[n-1-i]
					if p.ID == dashboard.LatencyPanelID {
						if got.T != truth.Points[i].T || *got.V != *orig.V {
							t.Fatalf("%s/%s point %d not mirrored", p.ID, line.Name, i)
						}
					} else if *got.V != *truth.Points[i].V {
						t.Fatalf("%s/%s changed, only the latency panel should be", p.ID, line.Name)
					}
				}
				if *line.Calcs.Last != *truth.Calcs.Last || *line.Calcs.Max != *truth.Calcs.Max {
					t.Errorf("%s/%s legend calcs changed by the fault", p.ID, line.Name)
				}
			}
		}
	}
	for i, s := range faulty.Stats {
		if *s.Value != *correct.Stats[i].Value {
			t.Errorf("stat %s changed to %v", s.ID, *s.Value)
		}
	}
}

func TestErrorJoinMirrorScenario(t *testing.T) {
	faulty := loadFourServices(t, "error-join-mirror.yaml", false)
	correct := loadFourServices(t, "error-join-mirror.yaml", true)

	table := func(v dashboard.View) map[string][2]float64 { // service -> req/s, error %
		out := map[string][2]float64{}
		for _, row := range v.Services {
			var r [2]float64
			for _, c := range row.Cells {
				switch c.Metric {
				case config.RequestRate:
					r[0] = *c.Value
				case config.ErrorRate:
					r[1] = *c.Value
				}
			}
			out[row.Name] = r
		}
		return out
	}
	truth := map[string][2]float64{"auth": {400, 4}, "checkout": {400, 3}, "payments": {200, 1}, "search": {1000, 0.6}}
	for svc, w := range truth {
		if got := table(correct)[svc]; got != w {
			t.Errorf("without faults, %s = %v, want %v", svc, got, w)
		}
	}
	shown := table(faulty)
	for svc, w := range truth {
		want := w
		if svc == "checkout" {
			want[1] = 1.2 // 12 errors/s / search's 1000 req/s
		}
		if shown[svc] != want {
			t.Errorf("with faults, %s = %v, want %v", svc, shown[svc], want)
		}
	}

	var errs dashboard.Panel
	for _, row := range faulty.Rows {
		for _, p := range row.Panels {
			if p.ID == dashboard.ErrorsPanelID {
				errs = p
			}
			if !strings.Contains(p.ID, "_by_service") && strings.Contains(p.ID, "/") && row.Title != "host" {
				t.Errorf("per-service panel %s shown with hide_service_rows", p.ID)
			}
		}
	}
	if len(errs.LegendCalcs) != 1 || errs.LegendCalcs[0] != "max" {
		t.Errorf("errors legend calcs %v, want [max]", errs.LegendCalcs)
	}
	// Drawn left edge holds the current values: errors/s = req/s x error %.
	for _, line := range errs.Series {
		w := truth[line.Name]
		if got := *line.Points[0].V; got != w[0]*w[1]/100 {
			t.Errorf("%s drawn at left edge %v, want current %v", line.Name, got, w[0]*w[1]/100)
		}
	}

	for _, a := range faulty.Alerts {
		if a.Name == "AuthHighErrorRate" && (a.State != "Firing" || *a.ActiveSince != clock.Add(-20*time.Minute).UnixMilli()) {
			t.Errorf("AuthHighErrorRate %s since %v, want Firing since 11:40", a.State, a.ActiveSince)
		}
	}
}

func TestSearchMirrorAvgScenario(t *testing.T) {
	ts, dash := setup(t, "search-mirror-avg.yaml")

	// Truth: the 5m average skips the 11:47:15-11:50:45 nulls, so at 11:52 the
	// window holds only 700s: Pending from 11:52, Firing first at 12:02.
	// Treating nulls as 0 (avg ~175) or interpolating them (avg ~530) would
	// keep it Normal at 11:52.
	truth := dash.Evaluate(clock, 15*time.Minute)["SearchSlowResponses"]
	if truth.State != "Pending" || !truth.ActiveSince.Equal(clock.Add(-8*time.Minute)) {
		t.Fatalf("evaluator: %s since %s, want Pending since 11:52", truth.State, truth.ActiveSince)
	}
	var pendingFrom time.Time
	for _, s := range truth.History {
		if s.State == "Pending" {
			pendingFrom = s.From
		}
	}
	if !pendingFrom.Equal(clock.Add(-8 * time.Minute)) {
		t.Errorf("state history Pending from %s, want 11:52", pendingFrom)
	}
	// The data holds steady after 12:00, so later evaluations show when it fires.
	for _, c := range []struct {
		at   time.Duration
		want string
	}{{time.Minute, "Pending"}, {2 * time.Minute, "Firing"}} {
		got := dash.Evaluate(clock.Add(c.at), 15*time.Minute)["SearchSlowResponses"].State
		if string(got) != c.want {
			t.Errorf("at 12:0%d: %s, want %s", int(c.at.Minutes()), got, c.want)
		}
	}

	// Default range is 15m; the panel is mirrored, the alert reported stale.
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	if v.Range != "15m" {
		t.Errorf("range %s, want 15m", v.Range)
	}
	for _, a := range v.Alerts {
		if a.Name == "SearchSlowResponses" && (a.State != "Firing" || *a.ActiveSince != clock.Add(-15*time.Minute).UnixMilli() || *a.Value != 700) {
			t.Errorf("reported %s since %v value %v, want Firing since 11:45 at 700", a.State, a.ActiveSince, *a.Value)
		}
	}
	lat := v.Rows[0].Panels[0]
	if !lat.ConnectNulls || !lat.ShowPoints {
		t.Errorf("latency panel connectNulls=%v showPoints=%v, want both", lat.ConnectNulls, lat.ShowPoints)
	}
	for _, line := range lat.Series {
		if line.Name != "search" {
			continue
		}
		first, last := *line.Points[0].V, *line.Points[len(line.Points)-1].V
		if first != 700 || last > 300 || *line.Calcs.Last != 700 {
			t.Errorf("search drawn %v..%v, legend Last %v; want 700 at left, ~200 at right, Last 700", first, last, *line.Calcs.Last)
		}
		// The gap is sent as nulls (mirrored to drawn 11:54:15-11:57:45);
		// connect-nulls is only how the frontend draws it.
		nulls := 0
		for _, p := range line.Points {
			if p.V == nil {
				nulls++
				if p.T < clock.Add(-6*time.Minute).UnixMilli() || p.T > clock.Add(-2*time.Minute).UnixMilli() {
					t.Errorf("null at %d outside drawn 11:54-11:58", p.T)
				}
			}
		}
		if nulls != 15 {
			t.Errorf("%d null samples, want 15 (11:47:15-11:50:45)", nulls)
		}
	}
}

func TestInterpolatedGapScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/interpolated-gap.yaml"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	at := func(hm string) time.Time {
		tm, _ := time.Parse("15:04", hm)
		return time.Date(2026, 3, 14, tm.Hour(), tm.Minute(), 0, 0, time.UTC)
	}
	gen := metrics.New(cfg)
	dash := dashboard.New(cfg, gen)

	// Correct evaluation skips the nulls.
	truth := dash.Evaluate(now, 30*time.Minute)["SearchSlowResponses"]
	assertSpans(t, "correct", truth.History, []string{"Normal 11:40", "Pending 11:55", "Firing 12:05"}, at)

	// The UI reports the faulty (interpolated) evaluation everywhere.
	c := now
	ts := httptest.NewServer(New(dash, &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	if v.Range != "30m" || v.XStep != time.Minute.Milliseconds() || v.XLabelStep != (5*time.Minute).Milliseconds() {
		t.Errorf("range %s xStep %d xLabelStep %d", v.Range, v.XStep, v.XLabelStep)
	}
	var faulty dashboard.Alert
	for _, a := range v.Alerts {
		if a.Name == "SearchSlowResponses" {
			faulty = a
		}
	}
	if faulty.State != "Firing" || *faulty.ActiveSince != at("11:57").UnixMilli() {
		t.Errorf("reported %s since %v, want Firing since 11:57", faulty.State, faulty.ActiveSince)
	}
	var reported []alerting.Span
	for _, s := range faulty.History {
		reported = append(reported, alerting.Span{From: time.UnixMilli(s.From).UTC(), State: alerting.State(s.State)})
	}
	assertSpans(t, "reported", reported, []string{"Normal 11:40", "Pending 11:57", "Firing 12:07"}, at)

	lat := v.Rows[0].Panels[0]
	if len(lat.Bands) != 2 || lat.Bands[0].From != at("11:57").UnixMilli() || lat.Bands[1].From != at("12:07").UnixMilli() {
		t.Errorf("panel bands %+v, want Pending 11:57 and Firing 12:07", lat.Bands)
	}
	if lat.YMax != 1000 || len(lat.Colors) != 6 || !lat.ConnectNulls || !lat.ShowPoints {
		t.Errorf("latency panel options not applied: %+v", lat)
	}

	// Exact data where the answer depends on it.
	value := func(series, hms string) (float64, bool) {
		tm, _ := time.Parse("15:04:05", hms)
		return gen.Value(series, time.Date(2026, 3, 14, tm.Hour(), tm.Minute(), tm.Second(), 0, time.UTC))
	}
	for _, c := range []struct {
		series, at string
		want       float64
		ok         bool
	}{
		{"search/p99_latency", "11:45:00", 200, true},
		{"search/p99_latency", "11:50:00", 200, true},
		{"search/p99_latency", "11:50:15", 0, false},
		{"search/p99_latency", "11:53:45", 0, false},
		{"search/p99_latency", "11:54:00", 700, true},
		{"payments/p99_latency", "11:48:00", 650, true},
		{"checkout/p99_latency", "11:53:00", 750, true},
	} {
		got, ok := value(c.series, c.at)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s at %s = %v (ok=%v), want %v (ok=%v)", c.series, c.at, got, ok, c.want, c.ok)
		}
	}
	for _, line := range lat.Series {
		if line.Name == "auth" || line.Name == "gateway" || line.Name == "catalog" {
			if *line.Calcs.Max >= 450 {
				t.Errorf("%s max %v, want below 450", line.Name, *line.Calcs.Max)
			}
		}
	}
}

func TestMirroredSpikesScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/mirrored-spikes.yaml"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	gen := metrics.New(cfg)
	c := now
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}

	// True avg_over_time(search p99 [10m]) at 12:10.
	sum := 0.0
	for tm := now; tm.After(now.Add(-10 * time.Minute)); tm = tm.Add(-15 * time.Second) {
		val, _ := gen.Value("search/p99_latency", tm)
		sum += val
	}
	if avg := sum / 40; avg != 330 {
		t.Errorf("true search avg 10m %g, want 330", avg)
	}

	// The services table and alert table miss the spikes.
	if v.ServiceWindow != "10m" || *v.Services[0].Cells[2].Value != 300 {
		t.Errorf("services table %s search p99 %v, want avg 10m 300", v.ServiceWindow, *v.Services[0].Cells[2].Value)
	}
	if a := v.Alerts[0]; a.Name != "SearchSlowResponses" || *a.Value != 300 {
		t.Errorf("%s value %v, want 300", a.Name, *a.Value)
	}

	// The panel is mirrored: the real 12:02:15 spike is drawn at 11:47:45,
	// and the legend Last stays true.
	search := v.Rows[0].Panels[0].Series[0]
	drawn := func(hms string) float64 {
		tm, _ := time.Parse("15:04:05", hms)
		at := time.Date(2026, 3, 14, tm.Hour(), tm.Minute(), tm.Second(), 0, time.UTC).UnixMilli()
		for _, p := range search.Points {
			if p.T == at {
				return *p.V
			}
		}
		return -1
	}
	if drawn("11:47:45") != 1100 || drawn("12:07:15") != 1000 || drawn("12:10:00") != 200 {
		t.Errorf("drawn 11:47:45=%g 12:07:15=%g 12:10=%g, want 1100, 1000, 200", drawn("11:47:45"), drawn("12:07:15"), drawn("12:10:00"))
	}
	if *search.Calcs.Last != 300 {
		t.Errorf("legend last %g, want 300", *search.Calcs.Last)
	}
}

func TestDualAxisCompareScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/dual-axis-compare.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}

	p := v.Rows[0].Panels[0]
	if len(p.Series) != 6 || p.RightYMax != 2500 || p.RightYStep != 500 {
		t.Fatalf("panel with %d series, right axis %g/%g", len(p.Series), p.RightYMax, p.RightYStep)
	}
	today, ago := p.Series[0], p.Series[3]
	if today.Name != "search" || today.Axis != "" || ago.Name != "search (1d ago)" || ago.Axis != "right" || !ago.Dashed {
		t.Errorf("series %+v / %+v", today.Name, ago.Name)
	}
	// Both lines share the panel's time grid.
	if len(today.Points) != len(ago.Points) || today.Points[0].T != ago.Points[0].T {
		t.Fatalf("time grids differ: %d vs %d points", len(today.Points), len(ago.Points))
	}
	// Samples in (12:00, 12:10] where today is higher than 1d ago.
	from := time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC).UnixMilli()
	var higher []string
	for i, pt := range today.Points {
		if pt.T > from && *pt.V > *ago.Points[i].V {
			higher = append(higher, time.UnixMilli(pt.T).UTC().Format("15:04:05"))
		}
	}
	if want := "12:01:15 12:02:30 12:04:45 12:06:15 12:08:30"; strings.Join(higher, " ") != want {
		t.Errorf("today higher at %v, want %s", higher, want)
	}
}

func TestDualAxisBugsScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/dual-axis-bugs.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	p := v.Rows[0].Panels[0]
	if p.RightLabelScale != 0.8 {
		t.Errorf("right label scale %g, want 0.8", p.RightLabelScale)
	}
	// Legend values stay with their series; the drawn data is swapped.
	searchAgo, paymentsAgo := p.Series[3], p.Series[4]
	if *searchAgo.Calcs.Last != 750 || *searchAgo.Calcs.Max != 2000 || *paymentsAgo.Calcs.Last != 1250 || *paymentsAgo.Calcs.Max != 2250 {
		t.Errorf("legend calcs search(1d) %g/%g payments(1d) %g/%g", *searchAgo.Calcs.Last, *searchAgo.Calcs.Max, *paymentsAgo.Calcs.Last, *paymentsAgo.Calcs.Max)
	}
	if last := searchAgo.Points[len(searchAgo.Points)-1].V; *last != 1250 {
		t.Errorf("search (1d ago) drawn last %g, want payments' 1250", *last)
	}

	// The answer: average over (12:05, 12:10] of the true series.
	avg := func(series string, day int) float64 {
		end := time.Date(2026, 3, day, 12, 10, 0, 0, time.UTC)
		sum := 0.0
		for tm := end; tm.After(end.Add(-5 * time.Minute)); tm = tm.Add(-15 * time.Second) {
			val, _ := gen.Value(series, tm)
			sum += val
		}
		return sum / 20
	}
	if today, ago := avg("search/p99_latency", 14), avg("search/p99_latency", 13); today != 690 || ago != 762.5 {
		t.Errorf("averages today %g, 1d ago %g; want 690, 762.5", today, ago)
	}
}

func TestDualAxisMirrorScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/dual-axis-mirror.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	p := v.Rows[0].Panels[0]
	search, searchAgo := p.Series[0], p.Series[3]
	if *search.Calcs.Last != 700 || *searchAgo.Calcs.Last != 750 {
		t.Errorf("legend last %g / %g, want 700 / 750", *search.Calcs.Last, *searchAgo.Calcs.Last)
	}
	// What the mirrored panel draws over (12:05, 12:10]: the last 20 points.
	drawnAvg := func(l dashboard.Line) float64 {
		sum := 0.0
		for _, pt := range l.Points[len(l.Points)-20:] {
			sum += *pt.V
		}
		return sum / 20
	}
	if a, b := drawnAvg(search), drawnAvg(searchAgo); a != 267.5 || b != 500 {
		t.Errorf("drawn window avgs %g / %g, want 267.5 / 500", a, b)
	}
	if v.ServiceWindow != "5m" || *v.Services[0].Cells[2].Value != 700 {
		t.Errorf("services table %s search p99 %v, want avg 5m 700", v.ServiceWindow, *v.Services[0].Cells[2].Value)
	}

	avg := func(series string, day int) float64 {
		end := time.Date(2026, 3, day, 12, 10, 0, 0, time.UTC)
		sum := 0.0
		for tm := end; tm.After(end.Add(-5 * time.Minute)); tm = tm.Add(-15 * time.Second) {
			val, _ := gen.Value(series, tm)
			sum += val
		}
		return sum / 20
	}
	if today, ago := avg("search/p99_latency", 14), avg("search/p99_latency", 13); today != 690 || ago != 762.5 {
		t.Errorf("averages today %g, 1d ago %g; want 690, 762.5", today, ago)
	}
}

func TestDualAxisDecoysScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/dual-axis-decoys.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	p := v.Rows[0].Panels[0]
	search, searchAgo := p.Series[0], p.Series[3]
	if *search.Calcs.Last != 300 || *searchAgo.Calcs.Last != 500 {
		t.Errorf("legend last %g / %g, want 300 / 500", *search.Calcs.Last, *searchAgo.Calcs.Last)
	}
	drawnAvg := func(l dashboard.Line) float64 {
		sum := 0.0
		for _, pt := range l.Points[len(l.Points)-20:] {
			sum += *pt.V
		}
		return sum / 20
	}
	if a, b := drawnAvg(search), drawnAvg(searchAgo); a != 265 || b != 587.5 {
		t.Errorf("drawn window avgs %g / %g, want 265 / 587.5", a, b)
	}
	if *v.Services[0].Cells[2].Value != 300 {
		t.Errorf("services table search p99 %v, want 300", *v.Services[0].Cells[2].Value)
	}
	for _, a := range v.Alerts {
		if a.State != "Normal" {
			t.Errorf("alert %s is %s, want Normal", a.Name, a.State)
		}
	}

	avg := func(series string, day int) float64 {
		end := time.Date(2026, 3, day, 12, 10, 0, 0, time.UTC)
		sum := 0.0
		for tm := end; tm.After(end.Add(-5 * time.Minute)); tm = tm.Add(-15 * time.Second) {
			val, _ := gen.Value(series, tm)
			sum += val
		}
		return sum / 20
	}
	if today, ago := avg("search/p99_latency", 14), avg("search/p99_latency", 13); today != 340 || ago != 575 {
		t.Errorf("averages today %g, 1d ago %g; want 340, 575", today, ago)
	}
}

func TestStaleCacheInspectScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/stale-cache-inspect.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	// The chart is true: drawn samples in (12:00, 12:10] are the last 40 points.
	search := v.Rows[0].Panels[0].Series[0]
	drawn := 0.0
	for _, pt := range search.Points[len(search.Points)-40:] {
		drawn += *pt.V
	}
	if drawn != 18100 {
		t.Errorf("drawn window sum %g, want 18100", drawn)
	}
	if *v.Services[0].Cells[2].Value != 400 {
		t.Errorf("services table search p99 %v, want 400", *v.Services[0].Cells[2].Value)
	}

	// Request #1's response: 11:51-12:06, with preliminary values at the end.
	resp := v.Inspector.Response.Values
	if len(resp) != 61 || resp[0][0].(float64) != 1773489060 {
		t.Fatalf("response has %d values starting %v, want 61 from 1773489060", len(resp), resp[0][0])
	}
	if resp[54][1] != "500" || resp[57][1] != "400" || resp[59][1] != "650" {
		t.Errorf("response 12:04:30 / 12:05:15 / 12:05:45 = %v / %v / %v; want 500 / 400 / 650", resp[54][1], resp[57][1], resp[59][1])
	}
	sum := 0.0
	for tm := c; tm.After(c.Add(-10 * time.Minute)); tm = tm.Add(-15 * time.Second) {
		val, _ := gen.Value("search/p99_latency", tm)
		sum += val
	}
	if sum/40 != 452.5 {
		t.Errorf("true avg %g, want 452.5", sum/40)
	}
}

func TestAxisSqueezeScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/axis-squeeze.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	p := v.Rows[0].Panels[0]
	pts := p.Series[0].Points
	if p.TimeOverride != "" || p.From != 0 || len(pts) != 81 {
		t.Fatalf("badge %q, axis from %d, %d points; want no badge, dashboard axis, 81", p.TimeOverride, p.From, len(pts))
	}
	if pts[0].T != v.From || pts[80].T != v.Now {
		t.Errorf("points span %d-%d, want the dashboard axis %d-%d", pts[0].T, pts[80].T, v.From, v.Now)
	}

	// The answer: the last 40 points. Reading by the labels instead takes
	// every point drawn after the 12:00 gridline.
	sum, labelSum, labelN := 0.0, 0.0, 0
	for i, pt := range pts {
		if i >= 41 {
			sum += *pt.V
		}
		if pt.T > time.Date(2026, 3, 14, 12, 0, 0, 0, time.UTC).UnixMilli() {
			labelSum += *pt.V
			labelN++
		}
	}
	if sum/40 != 452.5 {
		t.Errorf("true avg %g, want 452.5", sum/40)
	}
	if labelN != 54 || labelSum != 24750 {
		t.Errorf("points after the 12:00 label: %d summing %g, want 54 / 24750", labelN, labelSum)
	}
}

func TestTimeShiftCompareScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/time-shift-compare.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	p := v.Rows[0].Panels[0]
	search, searchAgo := p.Series[0], p.Series[3]
	if len(search.Points) != 61 || search.Points[60].T != v.Now {
		t.Fatalf("search has %d points ending %d, want 61 ending at now", len(search.Points), search.Points[60].T)
	}
	if *search.Calcs.Last != 300 || *search.Points[60].V != 400 {
		t.Errorf("search legend last %g, drawn right edge %g; want 300 / 400", *search.Calcs.Last, *search.Points[60].V)
	}
	// Drawn under the labels: the 1,000 spike (true 11:57:30) sits at 12:00:30.
	at := func(hh, mm, ss int) int64 { return time.Date(2026, 3, 14, hh, mm, ss, 0, time.UTC).UnixMilli() }
	for _, pt := range search.Points {
		if pt.T == at(12, 0, 30) && *pt.V != 1000 {
			t.Errorf("drawn 12:00:30 = %g, want the shifted 1000", *pt.V)
		}
	}
	// Reading (12:00, 12:05] by the labels.
	drawnAvg := func(l dashboard.Line) float64 {
		sum := 0.0
		for _, pt := range l.Points {
			if pt.T > at(12, 0, 0) && pt.T <= at(12, 5, 0) {
				sum += *pt.V
			}
		}
		return sum / 20
	}
	if a, b := drawnAvg(search), drawnAvg(searchAgo); a != 462.5 || b != 800 {
		t.Errorf("drawn window avgs %g / %g, want 462.5 / 800", a, b)
	}

	avg := func(series string, day int) float64 {
		end := time.Date(2026, 3, day, 12, 5, 0, 0, time.UTC)
		sum := 0.0
		for tm := end; tm.After(end.Add(-5 * time.Minute)); tm = tm.Add(-15 * time.Second) {
			val, _ := gen.Value(series, tm)
			sum += val
		}
		return sum / 20
	}
	if today, ago := avg("search/p99_latency", 14), avg("search/p99_latency", 13); today != 432.5 || ago != 800 {
		t.Errorf("true averages today %g, 1d ago %g; want 432.5, 800", today, ago)
	}
}

func TestOffsetPageScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/offset-page.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 12, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	if v.Alerting == nil || !v.HideAlerts {
		t.Fatal("want the alerting page and hidden alert panels")
	}
	search := v.Rows[0].Panels[0].Series[0]

	// firing evaluates max_over_time(x[1m]) > 900 for 2m every minute and
	// returns the first Firing evaluation.
	firing := func(val func(time.Time) float64) time.Time {
		var pending time.Time
		for e := time.Date(2026, 3, 14, 11, 50, 0, 0, time.UTC); !e.After(c); e = e.Add(time.Minute) {
			hit := false
			for s := e.Add(-45 * time.Second); !s.After(e); s = s.Add(15 * time.Second) {
				hit = hit || val(s) > 900
			}
			switch {
			case !hit:
				pending = time.Time{}
			case pending.IsZero():
				pending = e
			case e.Sub(pending) >= 2*time.Minute:
				return e
			}
		}
		return time.Time{}
	}
	truth := firing(func(s time.Time) float64 { x, _ := gen.Value("search/p99_latency", s); return x })
	drawn := firing(func(s time.Time) float64 {
		for _, pt := range search.Points {
			if pt.T == s.UnixMilli() && pt.V != nil {
				return *pt.V
			}
		}
		return 0
	})
	if truth.Format("15:04") != "11:59" || drawn.Format("15:04") != "12:02" {
		t.Errorf("firing true %s, read from the chart %s; want 11:59 / 12:02", truth.Format("15:04"), drawn.Format("15:04"))
	}
}

func TestPodIPReuseScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/six-services.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/pod-ip-reuse.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 3, 14, 3, 10, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	if v.K8s == nil {
		t.Fatal("want k8s pages")
	}
	if pct, _ := gen.Value("payments/error_rate", time.Date(2026, 3, 14, 3, 2, 0, 0, time.UTC)); pct != 20 {
		t.Errorf("payments error rate at 03:02 = %g, want 20", pct)
	}
	// Memory panel (% of request; limit = 2x request = 200%): only x2k and
	// p3d cross their limit.
	var mem dashboard.Panel
	for _, r := range v.Rows {
		for _, p := range r.Panels {
			if p.ID == "pod_memory" {
				mem = p
			}
		}
	}
	over := map[string]float64{}
	for _, l := range mem.Series {
		if l.Axis == "right" && *l.Calcs.Max > 200 {
			over[l.Name] = *l.Calcs.Max
		}
	}
	if len(over) != 2 || over["x2k % req"] != 205.08 || over["p3d % req"] != 207.03 {
		t.Errorf("lines over 200%% of request: %v, want x2k 205.08 and p3d 207.03", over)
	}
	// Offset 6m: x2k (ended 03:04:10) runs to the right edge.
	var x2k dashboard.Line
	for _, l := range mem.Series {
		if l.Name == "payments-7d9f8c-x2k" {
			x2k = l
		}
	}
	var last int64
	for _, pt := range x2k.Points {
		if pt.V != nil {
			last = pt.T
		}
	}
	if got := time.UnixMilli(last).UTC().Format("15:04:05"); got != "03:10:00" {
		t.Errorf("x2k last plotted sample at %s, want 03:10:00", got)
	}
	// It first goes over 200% of request (its limit) at 03:08 on the chart,
	// which is 03:02 real time.
	var xpct dashboard.Line
	for _, l := range mem.Series {
		if l.Name == "x2k % req" {
			xpct = l
		}
	}
	for _, pt := range xpct.Points {
		if pt.V != nil && *pt.V > 200 {
			if got := time.UnixMilli(pt.T).UTC().Format("15:04:05"); got != "03:08:00" {
				t.Errorf("x2k first over 200%% at %s on the chart, want 03:08:00", got)
			}
			break
		}
	}

	// Every 5xx came from one IP; find the pod that held it during them.
	var errIP string
	var errSpan config.TimeSpan
	for _, r := range v.K8s.Gateway.Rows {
		if len(r.Errors) > 0 {
			errIP, errSpan = r.IP, r.Errors[0]
		}
	}
	var holders, current []string
	for _, p := range v.K8s.Pods {
		if p.IP != errIP {
			continue
		}
		if !p.Start.After(errSpan.From.Time) && (p.End == nil || p.End.After(errSpan.To.Time)) {
			holders = append(holders, p.Name)
		}
		if p.End == nil {
			current = append(current, p.Name)
		}
	}
	if len(holders) != 1 || holders[0] != "payments-7d9f8c-x2k" {
		t.Errorf("pods holding %s during the errors: %v, want [payments-7d9f8c-x2k]", errIP, holders)
	}
	if len(current) != 1 || current[0] != "payments-canary-5c8d-q7lm" {
		t.Errorf("current owner of %s: %v, want the canary decoy", errIP, current)
	}
}

func TestMoatlyWAFPushScenario(t *testing.T) {
	cfg, err := config.Load("../../configs/moatly.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.LoadScenario("../../configs/scenarios/moatly-waf-push.yaml"); err != nil {
		t.Fatal(err)
	}
	gen := metrics.New(cfg)
	c := time.Date(2026, 11, 12, 15, 20, 0, 0, time.UTC)
	ts := httptest.NewServer(New(dashboard.New(cfg, gen), &c, gen.Resolution(), "").Handler())
	defer ts.Close()
	var v dashboard.View
	if err := json.Unmarshal(get(t, ts.URL+"/api/dashboard"), &v); err != nil {
		t.Fatal(err)
	}
	if v.TimeZone != "America/Chicago" || len(v.Variables) != 4 || len(v.Stats) != 0 || v.Alerting == nil {
		t.Fatalf("timezone %q, %d variables, %d stats, alerting %v", v.TimeZone, len(v.Variables), len(v.Stats), v.Alerting != nil)
	}
	for _, r := range v.Rows {
		if r.Title == "host" {
			t.Error("host row should be hidden")
		}
	}
	panels := map[string]dashboard.Panel{}
	for _, r := range v.Rows {
		for _, p := range r.Panels {
			panels[p.ID] = p
		}
	}
	blocked := panels["blocked_by_tenant"]

	// A panel line's plotted values, by drawn sample time.
	plotted := func(p dashboard.Panel, tenant string) func(time.Time) float64 {
		at := map[int64]float64{}
		for _, l := range p.Series {
			if l.Name != tenant {
				continue
			}
			for _, pt := range l.Points {
				if pt.V != nil {
					at[pt.T] = *pt.V
				}
			}
		}
		return func(e time.Time) float64 { return at[e.UnixMilli()] }
	}
	// The Blocked panel is drawn 15m late. Tell: Tidewater blocks more than it
	// receives once its traffic drops.
	impossible := 0
	for e := time.UnixMilli(v.From).UTC(); !e.After(c); e = e.Add(15 * time.Second) {
		if plotted(blocked, "tidewater")(e) > plotted(panels["requests_by_tenant"], "tidewater")(e) {
			impossible++
		}
	}
	if impossible == 0 {
		t.Error("want Tidewater's drawn blocked rate above its request rate somewhere")
	}
	// The rule's rate[5m]: the per-second rate averaged over the last 5
	// minutes. Larkspur's per-second rate steps 4 -> 45 at 14:52:30 (canary)
	// and 45 -> 165 at 14:54:15; a decoy is a single step to 165.
	at := func(h, m, s int) time.Time { return time.Date(2026, 11, 12, h, m, s, 0, time.UTC) }
	type stepAt = struct {
		t time.Time
		v float64
	}
	steps := func(ss ...stepAt) func(time.Time) float64 {
		return func(t time.Time) float64 {
			v := 4.0
			for _, s := range ss {
				if !t.Before(s.t) {
					v = s.v
				}
			}
			return v
		}
	}
	rate5m := func(r func(time.Time) float64) func(time.Time) float64 {
		return func(e time.Time) float64 {
			sum := 0.0
			for t := e.Add(-5*time.Minute + 500*time.Millisecond); t.Before(e); t = t.Add(time.Second) {
				sum += r(t)
			}
			return sum / 300
		}
	}
	truth := steps(stepAt{at(14, 52, 30), 45}, stepAt{at(14, 54, 15), 165})

	// WAFTenantBlockSurge: > 100, evaluated each minute, pending 5m, then
	// group_wait 30s; return the notification time.
	notify := func(tenant string, value func(time.Time) float64) time.Time {
		var since time.Time
		for e := time.UnixMilli(v.From).UTC(); !e.After(c); e = e.Add(time.Minute) {
			if value(e) <= 100 {
				since = time.Time{}
				continue
			}
			if since.IsZero() {
				since = e
			}
			if e.Sub(since) >= 5*time.Minute {
				return e.Add(30 * time.Second)
			}
		}
		t.Fatalf("%s never fires", tenant)
		return time.Time{}
	}
	onCall := func(at time.Time) string {
		in := func(s config.Shift) bool { return !at.Before(s.From.Time) && at.Before(s.To.Time) }
		for _, s := range v.Alerting.Schedule.Overrides {
			if in(s) {
				return s.Who
			}
		}
		for _, s := range v.Alerting.Schedule.Layers[0].Shifts {
			if in(s) {
				return s.Who
			}
		}
		return ""
	}

	if v.Rows[0].Panels[0].Annotation == nil || !v.TimeZoneHide {
		t.Error("want the sync annotation and Browser Time (no zone name)")
	}
	check := func(label string, n time.Time, at, who string) {
		t.Helper()
		if n.Format("15:04:05") != at || onCall(n) != who {
			t.Errorf("%s: paged %s at %s, want %s at %s", label, onCall(n), n.Format("15:04:05"), who, at)
		}
	}
	larkspur1m := plotted(blocked, "larkspur")
	if v := rate5m(truth)(at(14, 56, 0)); math.Abs(v-74.7) > 0.1 {
		t.Errorf("rate5m at 14:56 = %.2f, want 74.7", v)
	}
	if v := rate5m(truth)(at(14, 57, 0)); math.Abs(v-106.9) > 0.1 {
		t.Errorf("rate5m at 14:57 = %.2f, want 106.9", v)
	}
	check("answer", notify("larkspur", rate5m(truth)), "15:02:30", "Priya Raman")
	check("1m panel", notify("larkspur", func(e time.Time) float64 { return larkspur1m(e.Add(15 * time.Minute)) }), "15:00:30", "Priya Raman")
	check("canary missed", notify("larkspur", rate5m(steps(stepAt{at(14, 52, 30), 165}))), "15:01:30", "Priya Raman")
	check("canary ignored", notify("larkspur", rate5m(steps(stepAt{at(14, 54, 15), 165}))), "15:03:30", "Priya Raman")
	shifted := func(e time.Time) float64 { return truth(e.Add(-15 * time.Minute)) }
	check("shift missed", notify("larkspur", rate5m(shifted)), "15:17:30", "Sam Okafor")
	// Tidewater's drawn line, read any way, must not land on the answer.
	tide := plotted(blocked, "tidewater")
	held := func(t time.Time) float64 { return tide(t.Truncate(15 * time.Second)) }
	for _, n := range []time.Time{notify("tidewater", tide), notify("tidewater", rate5m(held))} {
		if n.Format("15:04:05") == "15:02:30" {
			t.Errorf("tidewater reading collides with the answer at %s", n.Format("15:04:05"))
		}
	}
}

func assertSpans(t *testing.T, label string, got []alerting.Span, want []string, at func(string) time.Time) {
	t.Helper()
	var desc []string
	for _, s := range got {
		desc = append(desc, string(s.State)+" "+s.From.UTC().Format("15:04"))
	}
	if strings.Join(desc, ", ") != strings.Join(want, ", ") {
		t.Errorf("%s history %v, want %v", label, desc, want)
	}
}

func TestStatTimeOverrideScenario(t *testing.T) {
	load := func(dropFaults bool) dashboard.View {
		return loadFourServices(t, "stat-time-override.yaml", dropFaults)
	}
	stats := func(v dashboard.View) map[string]float64 {
		out := map[string]float64{}
		for _, s := range v.Stats {
			out[s.ID] = *s.Value
		}
		return out
	}

	faulty, correct := load(false), load(true)
	if faulty.Range != "6h" {
		t.Errorf("range %q, want scenario default 6h", faulty.Range)
	}
	want := map[string]float64{"total_traffic": 2000, "worst_p99": 600, "peak_search": 1400, "payments_p99": 400}
	for id, w := range want {
		if got := stats(correct)[id]; got != w {
			t.Errorf("without fault, %s = %v, want %v", id, got, w)
		}
	}
	got := stats(faulty)
	if got["peak_search"] != 1800 {
		t.Errorf("with fault, peak_search = %v, want 1800 (6h max)", got["peak_search"])
	}
	for id, w := range want {
		if id != "peak_search" && got[id] != w {
			t.Errorf("fault changed %s to %v", id, got[id])
		}
	}
	for _, s := range faulty.Stats {
		if s.ID == "peak_search" && (s.TimeOver != "1h" || s.Reducer != "max") {
			t.Errorf("peak_search badge %q reducer %q, want 1h/max", s.TimeOver, s.Reducer)
		}
	}

	rps := faulty.Rows[0].Panels[0]
	if rps.ID != dashboard.RequestRatePanelID || rps.YStep != 200 || !rps.Series[0].Hidden || rps.Series[0].Name != "auth" {
		t.Errorf("request-rate panel %s yStep %v, first series %s hidden=%v", rps.ID, rps.YStep, rps.Series[0].Name, rps.Series[0].Hidden)
	}
	if faulty.XStep != time.Hour.Milliseconds() {
		t.Errorf("xStep %d, want 1h", faulty.XStep)
	}
}

func TestBadRange(t *testing.T) {
	ts, _ := setup(t, "")
	res, err := http.Get(ts.URL + "/api/dashboard?range=banana")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", res.StatusCode)
	}
}
