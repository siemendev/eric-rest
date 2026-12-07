package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	w := httptest.NewRecorder()
	m.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return w.Body.String()
}

func TestQueue(t *testing.T) {
	m := New()
	m.Enqueued()
	m.Enqueued()
	m.Started(time.Millisecond)
	out := scrape(t, m)
	for _, want := range []string{"eric_rest_eric_queue_waiting 1\n", "eric_rest_eric_queue_running 1\n", "eric_rest_eric_queue_wait_seconds_count 1\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q", want)
		}
	}
	m.Finished()
	m.Abandoned(time.Second)
	out = scrape(t, m)
	for _, want := range []string{"eric_rest_eric_queue_waiting 0\n", "eric_rest_eric_queue_running 0\n", "eric_rest_eric_queue_wait_seconds_count 2\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q", want)
		}
	}
}

func TestProcessCodesAreBounded(t *testing.T) {
	m := New()
	for code := range int32(maxCodes + 20) {
		m.ProcessResult(code)
	}
	m.ProcessResult(1)
	out := scrape(t, m)
	if got := strings.Count(out, "eric_rest_eric_process_results_total{"); got != maxCodes+1 {
		t.Fatalf("%d series", got)
	}
	if !strings.Contains(out, `eric_rest_eric_process_results_total{code="other"} 20`) || !strings.Contains(out, `eric_rest_eric_process_results_total{code="1"} 2`) {
		t.Fatal(out)
	}
}

func TestNilRecordsNothing(_ *testing.T) {
	var m *Metrics
	m.Request("/", "GET", 200, time.Second)
	m.Call("version", ResultOK, time.Second)
	m.ProcessResult(0)
	m.Enqueued()
	m.Started(0)
	m.Abandoned(0)
	m.Finished()
}
