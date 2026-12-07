package server

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/internal/eric"
	"github.com/siemendev/eric-rest/internal/metrics"
)

func scrape(t *testing.T, h http.Handler) string {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("/metrics: %d", w.Code)
	}
	return w.Body.String()
}

func TestMetrics(t *testing.T) {
	f := &fakeERiC{out: map[string]string{"TaxOffice": "<r/>"}, code: 610301200}
	s := &Server{ERiC: f, ManufacturerID: "12345", TmpDir: t.TempDir(), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Metrics: metrics.New()}
	h := s.Handler()
	send := func(method, path, body string) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	}
	send(http.MethodGet, "/tax-offices/9198", "")
	send(http.MethodGet, "/tax-offices/2801", "")
	send(http.MethodGet, "/no/such/thing", "")
	send(http.MethodPost, "/data-sets/validate", `{"dataTypeVersion":"UStVA_2025","xml":"`+strings.ReplaceAll(withMarker, `"`, `\"`)+`"}`)
	f.code = 0
	send(http.MethodPost, "/data-sets/validate", `{"dataTypeVersion":"UStVA_2025","xml":"`+strings.ReplaceAll(withMarker, `"`, `\"`)+`"}`)

	out := scrape(t, h)
	for _, want := range []string{
		`eric_rest_http_requests_total{method="GET",route="/tax-offices/{number}",status="200"} 2`,
		`eric_rest_http_requests_total{method="GET",route="unmatched",status="404"} 1`,
		`eric_rest_http_requests_total{method="POST",route="/data-sets/validate",status="422"} 1`,
		`eric_rest_http_requests_total{method="POST",route="/data-sets/validate",status="200"} 1`,
		`eric_rest_http_request_duration_seconds_count{method="GET",route="/tax-offices/{number}"} 2`,
		`eric_rest_eric_calls_total{operation="tax_office",result="ok"} 2`,
		`eric_rest_eric_calls_total{operation="process",result="rejected"} 1`,
		`eric_rest_eric_calls_total{operation="process",result="ok"} 1`,
		`eric_rest_eric_call_duration_seconds_count{operation="process"} 2`,
		`eric_rest_data_set_results_total{code="0"} 1`,
		`eric_rest_data_set_results_total{code="610301200"} 1`,
		"go_goroutines ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s", want)
		}
	}
	if strings.Contains(out, "9198") || strings.Contains(out, "no/such") {
		t.Error("a raw path in the metrics")
	}
}

func TestMetricsClassifyERiCResults(t *testing.T) {
	m := metrics.New()
	f := &fakeERiC{}
	e := instrumented{ERiC: f, m: m}
	ctx := context.Background()
	_, _ = e.Version(ctx)
	f.err = &eric.Error{Code: 610001034, Message: "invalid"}
	_ = e.Check(ctx, eric.CheckIBAN, "x")
	f.err = io.ErrUnexpectedEOF
	_, _ = e.TaxOffices(ctx, "28")
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, _ = e.Decode(cancelled, eric.Certificate{}, "")

	out := scrape(t, m.Handler())
	for _, want := range []string{
		`eric_rest_eric_calls_total{operation="version",result="ok"} 1`,
		`eric_rest_eric_calls_total{operation="check",result="rejected"} 1`,
		`eric_rest_eric_calls_total{operation="tax_offices",result="failed"} 1`,
		`eric_rest_eric_calls_total{operation="decode",result="cancelled"} 1`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %s", want)
		}
	}
}

func TestMetricsAreLoggedAtDebug(t *testing.T) {
	s, out := logged(&fakeERiC{}, slog.LevelInfo)
	s.Metrics = metrics.New()
	if w := serve(s, httptest.NewRequest(http.MethodGet, "/metrics", nil)); w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	if out.Len() != 0 {
		t.Fatalf("/metrics logged at info: %s", out)
	}
}
