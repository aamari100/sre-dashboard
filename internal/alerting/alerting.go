// Package alerting evaluates threshold rules Prometheus/Grafana-style: on a
// fixed interval, a true condition makes a rule Pending, and it becomes Firing
// once the condition has held for the rule's `for` duration.
package alerting

import (
	"time"

	"sredashboard/internal/config"
)

type State string

const (
	Normal  State = "Normal"
	Pending State = "Pending"
	Firing  State = "Firing"
	NoData  State = "NoData"
)

type Span struct {
	From, To time.Time
	State    State
}

type Result struct {
	State       State
	ActiveSince time.Time // start of the current Pending/Firing episode; zero otherwise
	Value       float64   // reduced value at the last evaluation
	HasValue    bool
	LastEval    time.Time
	History     []Span // contiguous spans covering [HistoryFrom, Now]
}

// Sampler returns the rule's series value at t, or ok=false for no data.
type Sampler func(t time.Time) (v float64, ok bool)

type Options struct {
	Interval    time.Duration // evaluation interval
	Resolution  time.Duration // sample spacing inside the reducer window
	Start       time.Time     // first evaluation (warm-up before HistoryFrom)
	HistoryFrom time.Time     // history is clipped to [HistoryFrom, Now]
	Now         time.Time
}

func Evaluate(r config.Rule, sample Sampler, o Options) Result {
	first := o.Start.Truncate(o.Interval)
	if first.Before(o.Start) {
		first = first.Add(o.Interval)
	}
	last := o.Now.Truncate(o.Interval)

	var (
		res   Result
		state = Normal
		since time.Time
		evals []Span
	)
	for t := first; !t.After(last); t = t.Add(o.Interval) {
		v, ok := reduce(r.Reducer, r.Window, o.Resolution, sample, t)
		cond := r.NoDataState == "alerting"
		if ok {
			cond = compare(r.Op, v, r.Threshold)
		}

		switch {
		case !ok && r.NoDataState == "nodata":
			state, since = NoData, time.Time{}
		case cond:
			if state != Pending && state != Firing {
				state, since = Pending, t
			}
			if state == Pending && t.Sub(since) >= r.For {
				state = Firing
			}
		default:
			state, since = Normal, time.Time{}
		}

		evals = append(evals, Span{From: t, State: state})
		res.Value, res.HasValue, res.LastEval = v, ok, t
	}

	res.State, res.ActiveSince = state, since
	res.History = spans(evals, o.HistoryFrom, o.Now)
	return res
}

// spans turns per-evaluation states into merged spans clipped to [from, now].
func spans(evals []Span, from, now time.Time) []Span {
	var out []Span
	for i, e := range evals {
		end := now
		if i+1 < len(evals) {
			end = evals[i+1].From
		}
		start := e.From
		if start.Before(from) {
			start = from
		}
		if !end.After(start) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].State == e.State {
			out[n-1].To = end
			continue
		}
		out = append(out, Span{From: start, To: end, State: e.State})
	}
	return out
}

// reduce collects the samples in (t-window, t] at the given resolution and
// reduces them. Missing samples are skipped; no samples at all means no data.
func reduce(reducer string, window, resolution time.Duration, sample Sampler, t time.Time) (float64, bool) {
	n := 1
	if window > resolution {
		n = int(window / resolution)
	}
	var vals []float64 // newest first
	for k := 0; k < n; k++ {
		if v, ok := sample(t.Add(-time.Duration(k) * resolution)); ok {
			vals = append(vals, v)
		}
	}
	if len(vals) == 0 {
		return 0, false
	}
	out := vals[0]
	switch reducer {
	case "avg":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		out = sum / float64(len(vals))
	case "max":
		for _, v := range vals {
			out = max(out, v)
		}
	case "min":
		for _, v := range vals {
			out = min(out, v)
		}
	}
	return out, true
}

func compare(op string, v, threshold float64) bool {
	switch op {
	case ">":
		return v > threshold
	case ">=":
		return v >= threshold
	case "<":
		return v < threshold
	case "<=":
		return v <= threshold
	}
	return false
}
