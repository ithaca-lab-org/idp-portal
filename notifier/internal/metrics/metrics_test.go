package metrics

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestEventCountsByResult(t *testing.T) {
	m := New()
	m.Event(false)
	m.Event(false)
	m.Event(true)
	if got := testutil.ToFloat64(m.events.WithLabelValues("acked")); got != 2 {
		t.Fatalf("acked = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.events.WithLabelValues("nacked")); got != 1 {
		t.Fatalf("nacked = %v, want 1", got)
	}
}
