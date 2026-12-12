package dashboard

import (
	"math"
	"time"

	"sredashboard/internal/config"
)

// configuredStats computes the stat cards defined in the config. Each card
// aggregates its metric across services at every base-resolution sample in
// its window, then reduces over time. The window is the card's time override
// if it has one, else the dashboard range.
func (b *Builder) configuredStats(now time.Time, rng time.Duration) []Stat {
	ignoreOverride := map[string]bool{}
	for _, f := range b.faults() {
		if f.Type == config.FaultIgnoreTimeOverride {
			ignoreOverride[f.Stat] = true
		}
	}

	var out []Stat
	for _, spec := range b.cfg.Stats {
		window := rng
		st := Stat{ID: spec.ID, Title: spec.Title, Unit: config.Unit(spec.Metric), Reducer: spec.Reducer}
		if spec.Time > 0 {
			st.TimeOver = fmtDuration(spec.Time)
			// The fault keeps the badge but drops the override.
			if !ignoreOverride[spec.ID] {
				window = spec.Time
			}
		}
		if v, ok := b.statValue(spec, now, window); ok {
			st.Value = &v
		}
		out = append(out, st)
	}
	return out
}

func (b *Builder) statValue(spec config.StatSpec, now time.Time, window time.Duration) (float64, bool) {
	var ids []string
	switch {
	case spec.Metric == config.CPU || spec.Metric == config.Memory:
		ids = []string{config.SeriesID(config.HostService, spec.Metric)}
	case spec.Service != "":
		ids = []string{config.SeriesID(spec.Service, spec.Metric)}
	default:
		for _, s := range b.cfg.Metrics.Services {
			ids = append(ids, config.SeriesID(s.Name, spec.Metric))
		}
	}

	res := b.gen.Resolution()
	now = now.Truncate(res)
	var vals []float64 // oldest first
	// Samples in (now-window, now], matching the alert reducers.
	for t := now.Add(-window).Add(res); !t.After(now); t = t.Add(res) {
		agg, have := 0.0, false
		for _, id := range ids {
			v, ok := b.gen.Value(id, t)
			if !ok {
				continue
			}
			switch {
			case !have:
				agg = v
			case spec.Aggregate == "max":
				agg = math.Max(agg, v)
			default:
				agg += v
			}
			have = true
		}
		if have {
			vals = append(vals, agg)
		}
	}
	if len(vals) == 0 {
		return 0, false
	}

	out := vals[len(vals)-1]
	switch spec.Reducer {
	case "max":
		for _, v := range vals {
			out = math.Max(out, v)
		}
	case "min":
		for _, v := range vals {
			out = math.Min(out, v)
		}
	case "avg":
		sum := 0.0
		for _, v := range vals {
			sum += v
		}
		out = sum / float64(len(vals))
	}
	return math.Round(out*1e4) / 1e4, true
}

// compareLine reads a series `offset` earlier over the view's range and
// shifts it forward onto the current time axis.
func (b *Builder) compareLine(cmp config.Compare, v *View) Line {
	from, now := time.UnixMilli(v.From).UTC(), time.UnixMilli(v.Now).UTC()
	step := time.Duration(v.Step) * time.Millisecond
	pts, _ := b.gen.Range(cmp.Series, from.Add(-cmp.Offset), now.Add(-cmp.Offset), step)
	for i := range pts {
		pts[i].T += cmp.Offset.Milliseconds()
	}
	axis := cmp.Axis
	if axis == "left" {
		axis = ""
	}
	return Line{Name: cmp.Name, Points: pts, Calcs: calcs(pts), Axis: axis, Dashed: cmp.Dashed}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// applyPanelOptions applies the scenario's per-panel display settings.
func (b *Builder) applyPanelOptions(v *View) {
	if b.cfg.Scenario == nil {
		return
	}
	for ri := range v.Rows {
		for pi := range v.Rows[ri].Panels {
			p := &v.Rows[ri].Panels[pi]
			opt, ok := b.cfg.Scenario.Panels[p.ID]
			if !ok {
				continue
			}
			p.YStep = opt.YStep
			p.LegendCalcs = opt.LegendCalcs
			p.ConnectNulls = opt.ConnectNulls
			p.ShowPoints = opt.ShowPoints
			p.YMax = opt.YMax
			p.Colors = opt.Colors
			p.RightYMax, p.RightYStep, p.RightLabel = opt.RightYMax, opt.RightYStep, opt.RightLabel
			if opt.Title != "" {
				p.Title = opt.Title
			}
			if opt.TimeOverride > 0 && p.ID == config.LatencyPanelID {
				now := time.UnixMilli(v.Now).UTC()
				from := now.Add(-opt.TimeOverride)
				for li := range p.Series {
					pts, _ := b.gen.Range(config.SeriesID(p.Series[li].Name, config.P99Latency), from, now, time.Duration(v.Step)*time.Millisecond)
					p.Series[li].Points, p.Series[li].Calcs = pts, calcs(pts)
				}
				p.TimeOverride, p.From = fmtDuration(opt.TimeOverride), from.UnixMilli()
			}
			if opt.Offset > 0 && p.ID == config.LatencyPanelID {
				from, now := time.UnixMilli(v.From).UTC(), time.UnixMilli(v.Now).UTC()
				for li := range p.Series {
					pts, _ := b.gen.Range(config.SeriesID(p.Series[li].Name, config.P99Latency), from.Add(-opt.Offset), now.Add(-opt.Offset), time.Duration(v.Step)*time.Millisecond)
					for k := range pts {
						pts[k].T += opt.Offset.Milliseconds()
					}
					p.Series[li].Points, p.Series[li].Calcs = pts, calcs(pts)
				}
			}
			p.Query = opt.Query
			if a := opt.Annotation; a != nil {
				p.Annotation = &Annotation{
					T: a.At.UnixMilli(), BoxFrom: a.BoxFrom.UnixMilli(), BoxTo: a.BoxTo.UnixMilli(),
					Title: a.Title, Text: a.Text, Tags: a.Tags,
				}
			}
			if len(opt.OnlySeries) > 0 {
				var kept []Line
				for _, l := range p.Series {
					if contains(opt.OnlySeries, l.Name) {
						kept = append(kept, l)
					}
				}
				p.Series = kept
			}
			for _, cmp := range opt.Compare {
				p.Series = append(p.Series, b.compareLine(cmp, v))
			}
			if opt.BandsFrom != "" {
				// Bands follow the alert as reported, faults included.
				for _, a := range v.Alerts {
					if a.Name != opt.BandsFrom {
						continue
					}
					for _, s := range a.History {
						if s.State == "Pending" || s.State == "Firing" {
							p.Bands = append(p.Bands, s)
						}
					}
				}
			}
			for li := range p.Series {
				for _, name := range opt.HiddenSeries {
					if p.Series[li].Name == name {
						p.Series[li].Hidden = true
					}
				}
			}
		}
	}
}
