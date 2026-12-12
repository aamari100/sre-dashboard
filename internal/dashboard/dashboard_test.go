package dashboard

import (
	"testing"
	"time"

	"sredashboard/internal/config"
	"sredashboard/internal/metrics"
)

func TestAutoStep(t *testing.T) {
	cases := map[time.Duration]time.Duration{
		15 * time.Minute: 15 * time.Second,
		time.Hour:        15 * time.Second,
		6 * time.Hour:    time.Minute,
		24 * time.Hour:   5 * time.Minute,
	}
	for rng, want := range cases {
		if got := AutoStep(rng, 15*time.Second); got != want {
			t.Errorf("AutoStep(%s) = %s, want %s", rng, got, want)
		}
	}
}

// In the demo config, only the series with recurring incidents should ever
// cross a threshold; normal operation stays clear of every other rule.
func TestDemoNormalOperationStaysClear(t *testing.T) {
	cfg, err := config.Load("../../configs/demo.yaml")
	if err != nil {
		t.Fatal(err)
	}
	b := New(cfg, metrics.New(cfg))
	incident := map[string]bool{"CheckoutHighErrorRate": true, "PaymentsSlowResponses": true, "SearchSlowResponses": true}
	now := time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC)
	for name, res := range b.Evaluate(now.Add(24*time.Hour), 24*time.Hour) {
		if incident[name] {
			continue
		}
		for _, s := range res.History {
			if s.State != "Normal" {
				t.Errorf("%s was %s from %s to %s", name, s.State, s.From, s.To)
			}
		}
	}
}
