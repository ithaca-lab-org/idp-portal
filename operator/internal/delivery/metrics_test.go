package delivery

import (
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	idpv1alpha1 "github.com/ithaca-lab-org/idp-portal/operator/api/v1alpha1"
)

func runIn(name, phase string) *idpv1alpha1.DeliveryRun {
	return &idpv1alpha1.DeliveryRun{
		ObjectMeta: metav1.ObjectMeta{Namespace: "demo", Name: name},
		Spec:       idpv1alpha1.DeliveryRunSpec{Pipeline: "orders", Ref: goodSHA},
		Status:     idpv1alpha1.DeliveryRunStatus{Phase: phase},
	}
}

func TestStateCollectorCountsByPhaseIncludingZeros(t *testing.T) {
	c := newClient(t,
		runIn("a", ""), runIn("b", idpv1alpha1.DeliveryRunRunning), runIn("c", idpv1alpha1.DeliveryRunSucceeded), runIn("d", idpv1alpha1.DeliveryRunSucceeded),
		pipelineObj(goodRepo))
	reg := prometheus.NewRegistry()
	reg.MustRegister(&stateCollector{c: c})

	want := `
# HELP idp_delivery_runs DeliveryRuns that exist now, by phase (a run without a phase counts as PENDING). Runs are never deleted by the portal, so SUCCEEDED and FAILED only grow until the namespace is deleted.
# TYPE idp_delivery_runs gauge
idp_delivery_runs{phase="FAILED"} 0
idp_delivery_runs{phase="PENDING"} 1
idp_delivery_runs{phase="RUNNING"} 1
idp_delivery_runs{phase="SUCCEEDED"} 2
# HELP idp_delivery_pipelines DeliveryPipelines that exist now, by phase (a pipeline without a phase counts as PENDING).
# TYPE idp_delivery_pipelines gauge
idp_delivery_pipelines{phase="BUILDING"} 0
idp_delivery_pipelines{phase="FAILED"} 0
idp_delivery_pipelines{phase="PENDING"} 1
idp_delivery_pipelines{phase="READY"} 0
`
	if err := testutil.GatherAndCompare(reg, strings.NewReader(want), "idp_delivery_runs", "idp_delivery_pipelines"); err != nil {
		t.Fatal(err)
	}
}

func TestObserveFinishedCountsAndTimes(t *testing.T) {
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	run := runIn("x", idpv1alpha1.DeliveryRunRunning)
	run.CreationTimestamp = metav1.NewTime(created)

	before := testutil.ToFloat64(runsFinished.WithLabelValues(idpv1alpha1.DeliveryRunSucceeded))
	observeFinished(run, idpv1alpha1.DeliveryRunSucceeded, created.Add(90*time.Second))
	if got := testutil.ToFloat64(runsFinished.WithLabelValues(idpv1alpha1.DeliveryRunSucceeded)) - before; got != 1 {
		t.Fatalf("finished counter delta = %v, want 1", got)
	}
	// A clock that went backwards must not record a negative duration.
	n := testutil.CollectAndCount(runDuration)
	observeFinished(run, idpv1alpha1.DeliveryRunFailed, created.Add(-time.Minute))
	if testutil.CollectAndCount(runDuration) != n {
		t.Fatal("series count changed")
	}
}
