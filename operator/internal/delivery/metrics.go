package delivery

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/client"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"

	idpv1alpha1 "github.com/ithaca-lab-org/idp-portal/operator/api/v1alpha1"
)

// Delivery outcome metrics (idp-infra ADR 0013, phase 2d). The only label is the phase, which is a
// fixed set: never a namespace, a pipeline name, a commit or a user, so the number of series is
// constant whatever the tenants do. They are served by the manager's metrics endpoint.
var (
	runsFinished = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "idp_delivery_runs_finished_total",
		Help: "DeliveryRuns that reached a terminal phase, by phase (SUCCEEDED or FAILED). Counted when the status write succeeded; a controller restart between the write and the count can lose one.",
	}, []string{"phase"})
	runDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "idp_delivery_run_duration_seconds",
		Help:    "Seconds from the creation of a DeliveryRun to its terminal phase, by phase. RunTimeout (30 minutes) is the upper bound.",
		Buckets: []float64{10, 30, 60, 120, 300, 600, 900, 1200, 1800},
	}, []string{"phase"})
	runsDesc = prometheus.NewDesc("idp_delivery_runs",
		"DeliveryRuns that exist now, by phase (a run without a phase counts as PENDING). Runs are never deleted by the portal, so SUCCEEDED and FAILED only grow until the namespace is deleted.",
		[]string{"phase"}, nil)
	pipelinesDesc = prometheus.NewDesc("idp_delivery_pipelines",
		"DeliveryPipelines that exist now, by phase (a pipeline without a phase counts as PENDING).",
		[]string{"phase"}, nil)

	runPhases      = []string{idpv1alpha1.DeliveryRunPending, idpv1alpha1.DeliveryRunRunning, idpv1alpha1.DeliveryRunSucceeded, idpv1alpha1.DeliveryRunFailed}
	pipelinePhases = []string{idpv1alpha1.DeliveryPhasePending, idpv1alpha1.DeliveryPhaseBuilding, idpv1alpha1.DeliveryPhaseReady, idpv1alpha1.DeliveryPhaseFailed}
)

func init() {
	ctrlmetrics.Registry.MustRegister(runsFinished, runDuration)
	// Both series exist from the start, so rate() over a quiet controller is 0, not absent.
	for _, p := range []string{idpv1alpha1.DeliveryRunSucceeded, idpv1alpha1.DeliveryRunFailed} {
		runsFinished.WithLabelValues(p)
		runDuration.WithLabelValues(p)
	}
}

// observeFinished records a run that reached a terminal phase.
func observeFinished(run *idpv1alpha1.DeliveryRun, phase string, now time.Time) {
	runsFinished.WithLabelValues(phase).Inc()
	if secs := now.Sub(run.CreationTimestamp.Time).Seconds(); secs >= 0 {
		runDuration.WithLabelValues(phase).Observe(secs)
	}
}

// stateCollector counts the runs and pipelines by phase at scrape time, from the manager's cache
// (no API call per scrape).
type stateCollector struct{ c client.Reader }

// RegisterStateCollector adds the idp_delivery_runs and idp_delivery_pipelines gauges; r should be
// the manager's cache-backed client.
func RegisterStateCollector(r client.Reader) error {
	return ctrlmetrics.Registry.Register(&stateCollector{c: r})
}

func (s *stateCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- runsDesc
	ch <- pipelinesDesc
}

func (s *stateCollector) Collect(ch chan<- prometheus.Metric) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	runs := &idpv1alpha1.DeliveryRunList{}
	if err := s.c.List(ctx, runs); err != nil {
		ch <- prometheus.NewInvalidMetric(runsDesc, err)
	} else {
		counts := map[string]int{}
		for i := range runs.Items {
			counts[phaseOr(runs.Items[i].Status.Phase, idpv1alpha1.DeliveryRunPending)]++
		}
		emit(ch, runsDesc, runPhases, counts)
	}

	pipes := &idpv1alpha1.DeliveryPipelineList{}
	if err := s.c.List(ctx, pipes); err != nil {
		ch <- prometheus.NewInvalidMetric(pipelinesDesc, err)
	} else {
		counts := map[string]int{}
		for i := range pipes.Items {
			counts[phaseOr(pipes.Items[i].Status.Phase, idpv1alpha1.DeliveryPhasePending)]++
		}
		emit(ch, pipelinesDesc, pipelinePhases, counts)
	}
}

func phaseOr(p, def string) string {
	if p == "" {
		return def
	}
	return p
}

// emit sends every known phase, zero included, so a phase that empties does not vanish.
func emit(ch chan<- prometheus.Metric, d *prometheus.Desc, phases []string, counts map[string]int) {
	for _, p := range phases {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, float64(counts[p]), p)
	}
}
