package alerting

import (
	"testing"
	"time"

	"sredashboard/internal/config"
)

var t0 = time.Date(2026, 3, 14, 11, 0, 0, 0, time.UTC)

// steps builds a sampler that is piecewise-constant: each entry holds from its
// offset until the next. A negative value means no data.
func steps(entries ...any) Sampler {
	type step struct {
		at time.Duration
		v  float64
	}
	var ss []step
	for i := 0; i < len(entries); i += 2 {
		ss = append(ss, step{entries[i].(time.Duration), entries[i+1].(float64)})
	}
	return func(t time.Time) (float64, bool) {
		v := -1.0
		for _, s := range ss {
			if !t.Before(t0.Add(s.at)) {
				v = s.v
			}
		}
		return v, v >= 0
	}
}

func opts(now time.Duration) Options {
	return Options{
		Interval:    time.Minute,
		Resolution:  15 * time.Second,
		Start:       t0,
		HistoryFrom: t0,
		Now:         t0.Add(now),
	}
}

func rule(op string, threshold float64, forDur time.Duration) config.Rule {
	return config.Rule{Name: "r", Op: op, Threshold: threshold, For: forDur, Reducer: "last", NoDataState: "nodata"}
}

const m = time.Minute

func TestStateMachine(t *testing.T) {
	cases := []struct {
		name        string
		rule        config.Rule
		data        Sampler
		now         time.Duration
		want        State
		activeSince time.Duration // -1 for none
		history     []Span        // offsets in minutes via span()
	}{
		{
			name: "short spike under for never fires",
			rule: rule(">", 2, 5*m),
			data: steps(0*m, 1.0, 10*m, 3.0, 13*m, 1.0),
			now:  30 * m,
			want: Normal, activeSince: -1,
			history: []Span{span(0, 10, Normal), span(10, 13, Pending), span(13, 30, Normal)},
		},
		{
			name: "sustained breach fires exactly at t0+for",
			rule: rule(">", 2, 5*m),
			data: steps(0*m, 1.0, 10*m, 3.0),
			now:  30 * m,
			want: Firing, activeSince: 10 * m,
			history: []Span{span(0, 10, Normal), span(10, 15, Pending), span(15, 30, Firing)},
		},
		{
			name: "still pending one interval before for elapses",
			rule: rule(">", 2, 5*m),
			data: steps(0*m, 1.0, 10*m, 3.0),
			now:  14*m + 59*time.Second,
			want: Pending, activeSince: 10 * m,
		},
		{
			name: "recovery resets, second breach starts a new episode",
			rule: rule(">", 2, 5*m),
			data: steps(0*m, 3.0, 8*m, 1.0, 12*m, 3.0),
			now:  14 * m,
			want: Pending, activeSince: 12 * m,
			history: []Span{span(0, 5, Pending), span(5, 8, Firing), span(8, 12, Normal), span(12, 14, Pending)},
		},
		{
			name: "for 0 fires immediately",
			rule: rule(">", 2, 0),
			data: steps(0*m, 1.0, 10*m, 3.0),
			now:  12 * m,
			want: Firing, activeSince: 10 * m,
			history: []Span{span(0, 10, Normal), span(10, 12, Firing)},
		},
		{name: "equal to threshold with > is normal", rule: rule(">", 2, 0), data: steps(0*m, 2.0), now: 5 * m, want: Normal, activeSince: -1},
		{name: "equal to threshold with >= fires", rule: rule(">=", 2, 0), data: steps(0*m, 2.0), now: 5 * m, want: Firing, activeSince: 0},
		{name: "equal to threshold with < is normal", rule: rule("<", 2, 0), data: steps(0*m, 2.0), now: 5 * m, want: Normal, activeSince: -1},
		{name: "equal to threshold with <= fires", rule: rule("<=", 2, 0), data: steps(0*m, 2.0), now: 5 * m, want: Firing, activeSince: 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := Evaluate(c.rule, c.data, opts(c.now))
			if res.State != c.want {
				t.Fatalf("state %s, want %s", res.State, c.want)
			}
			if c.activeSince < 0 && !res.ActiveSince.IsZero() {
				t.Errorf("activeSince %s, want none", res.ActiveSince)
			}
			if c.activeSince >= 0 && !res.ActiveSince.Equal(t0.Add(c.activeSince)) {
				t.Errorf("activeSince %s, want t0+%s", res.ActiveSince.Sub(t0), c.activeSince)
			}
			if c.history != nil {
				assertHistory(t, res.History, c.history)
			}
		})
	}
}

func TestReducers(t *testing.T) {
	// The 1m window ending at t0+10m holds samples at 9:15, 9:30, 9:45 and 10:00:
	// 1, 5, 3, 3.
	data := steps(0*m, 0.0, 9*m+15*time.Second, 1.0, 9*m+30*time.Second, 5.0, 9*m+45*time.Second, 3.0)
	cases := []struct {
		reducer string
		want    float64
	}{
		{"last", 3},
		{"avg", 3},
		{"max", 5},
		{"min", 1},
	}
	for _, c := range cases {
		t.Run(c.reducer, func(t *testing.T) {
			r := rule(">", 100, 0)
			r.Reducer, r.Window = c.reducer, time.Minute
			res := Evaluate(r, data, opts(10*m))
			if !res.HasValue || res.Value != c.want {
				t.Fatalf("value %v (has=%v), want %v", res.Value, res.HasValue, c.want)
			}
		})
	}
}

func TestReducerSkipsMissingSamples(t *testing.T) {
	// Data stops at 9m30s, so the 1m window at 10m has only the 9m15s sample.
	data := steps(0*m, 4.0, 9*m+30*time.Second, -1.0)
	r := rule(">", 100, 0)
	r.Reducer, r.Window = "avg", time.Minute
	res := Evaluate(r, data, opts(10*m))
	if !res.HasValue || res.Value != 4 {
		t.Fatalf("value %v (has=%v), want 4", res.Value, res.HasValue)
	}
}

func TestNoData(t *testing.T) {
	data := steps(0*m, 3.0, 10*m, -1.0)
	cases := []struct {
		noData string
		want   State
	}{
		{"nodata", NoData},
		{"normal", Normal},
		{"alerting", Firing},
	}
	for _, c := range cases {
		t.Run(c.noData, func(t *testing.T) {
			r := rule(">", 2, 5*m)
			r.NoDataState = c.noData
			res := Evaluate(r, data, opts(20*m))
			if res.State != c.want {
				t.Fatalf("state %s, want %s", res.State, c.want)
			}
			if res.HasValue {
				t.Error("expected no value at last evaluation")
			}
		})
	}
}

func TestHistoryClippedToRange(t *testing.T) {
	o := opts(30 * m)
	o.HistoryFrom = t0.Add(12 * m)
	res := Evaluate(rule(">", 2, 5*m), steps(0*m, 1.0, 10*m, 3.0), o)
	assertHistory(t, res.History, []Span{span(12, 15, Pending), span(15, 30, Firing)})
	if !res.ActiveSince.Equal(t0.Add(10 * m)) {
		t.Errorf("activeSince should come from warm-up, got t0+%s", res.ActiveSince.Sub(t0))
	}
}

func span(from, to int, s State) Span {
	return Span{From: t0.Add(time.Duration(from) * m), To: t0.Add(time.Duration(to) * m), State: s}
}

func assertHistory(t *testing.T, got, want []Span) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("history has %d spans, want %d: %v", len(got), len(want), fmtSpans(got))
	}
	for i := range want {
		if !got[i].From.Equal(want[i].From) || !got[i].To.Equal(want[i].To) || got[i].State != want[i].State {
			t.Fatalf("history %v, want %v", fmtSpans(got), fmtSpans(want))
		}
	}
}

func fmtSpans(ss []Span) []string {
	var out []string
	for _, s := range ss {
		out = append(out, s.From.Sub(t0).String()+"-"+s.To.Sub(t0).String()+" "+string(s.State))
	}
	return out
}
