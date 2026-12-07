// Package metrics exposes Prometheus metrics for the notifier: Go runtime and process collectors plus
// a counter of handled order events by outcome. Served on its own listener (METRICS_ADDR, off by
// default); a NetworkPolicy lets only Prometheus reach it (idp-infra ADR 0013, phase 2c).
package metrics

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds the registry and the event counter.
type Metrics struct {
	Registry *prometheus.Registry
	events   *prometheus.CounterVec
}

// New registers the collectors on a fresh registry.
func New() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	m := &Metrics{
		Registry: reg,
		events: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "idp_notifier_events_total",
			Help: "Order events received by the notifier, by result (acked, nacked).",
		}, []string{"result"}),
	}
	reg.MustRegister(m.events)
	// Both series exist from the start, so a rate() over a quiet notifier is 0, not absent.
	m.events.WithLabelValues("acked")
	m.events.WithLabelValues("nacked")
	return m
}

// Event records one handled event; nacked is true when it will be redelivered.
func (m *Metrics) Event(nacked bool) {
	if nacked {
		m.events.WithLabelValues("nacked").Inc()
		return
	}
	m.events.WithLabelValues("acked").Inc()
}

// Serve serves /metrics on addr until ctx is done. An empty addr (the default) serves nothing.
func (m *Metrics) Serve(ctx context.Context, addr string) {
	if addr == "" {
		return
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(m.Registry, promhttp.HandlerOpts{}))
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	go func() {
		slog.Info("metrics listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Metrics are never worth stopping the notifier for.
			slog.Error("metrics server", "err", err)
		}
	}()
}
