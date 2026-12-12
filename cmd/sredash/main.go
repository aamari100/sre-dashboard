package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"sredashboard/internal/config"
	"sredashboard/internal/dashboard"
	"sredashboard/internal/metrics"
	"sredashboard/internal/server"
)

func main() {
	configPath := flag.String("config", "configs/demo.yaml", "path to YAML config")
	scenarioPath := flag.String("scenario", "", "path to a scenario YAML (overrides the config's scenario block)")
	addr := flag.String("addr", "", "listen address (overrides config)")
	static := flag.String("static", "", "directory of built frontend to serve (overrides config)")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatal(err)
	}
	if *scenarioPath != "" {
		if err := cfg.LoadScenario(*scenarioPath); err != nil {
			log.Fatal(err)
		}
	}
	if *addr != "" {
		cfg.Server.Addr = *addr
	}
	if *static != "" {
		cfg.Server.StaticDir = *static
	}

	var clock *time.Time
	if sc := cfg.Scenario; sc != nil {
		log.Printf("scenario %q active", sc.Name)
		if sc.Clock != nil {
			t := sc.Clock.UTC()
			clock = &t
			log.Printf("clock frozen at %s", t.Format(time.RFC3339))
		}
		for _, f := range sc.Faults {
			log.Printf("FAULT ACTIVE: %s", f)
		}
	}

	gen := metrics.New(cfg)
	dash := dashboard.New(cfg, gen)
	if clock != nil {
		for _, line := range dash.EvaluatorReport(*clock, dash.DefaultRange()) {
			log.Printf("EVALUATOR CHECK: %s", line)
		}
	}
	srv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           server.New(dash, clock, gen.Resolution(), cfg.Server.StaticDir).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("sredash listening on %s (config %s)", cfg.Server.Addr, *configPath)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
