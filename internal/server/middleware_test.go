package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func records(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var got []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		got = append(got, m)
	}
	return got
}

func logged(f *fakeERiC, level slog.Level) (*Server, *bytes.Buffer) {
	var out bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: level}))
	return &Server{ERiC: f, ManufacturerID: "12345", Log: log}, &out
}

func serve(s *Server, r *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, r)
	return w
}

func TestRequestIDIsEchoedOrGenerated(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	cases := map[string]bool{"": false, "abc-123_X.y:z": true, "with space": false, "a\nb": false, strings.Repeat("a", 129): false}
	for sent, kept := range cases {
		r := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		if sent != "" {
			r.Header["X-Request-Id"] = []string{sent}
		}
		got := serve(s, r).Header().Get("X-Request-ID")
		if kept && got != sent {
			t.Errorf("%q: echoed %q", sent, got)
		}
		if !kept && (got == "" || got == sent || !saneRequestID.MatchString(got)) {
			t.Errorf("%q: generated %q", sent, got)
		}
	}
}

func TestAccessLog(t *testing.T) {
	s, out := logged(&fakeERiC{out: map[string]string{"SelectionLists": `<r/>`}}, slog.LevelInfo)
	r := httptest.NewRequest(http.MethodGet, "/data-types/ESt_2025/selection-lists?field=0104110", nil)
	r.Header.Set("X-Request-ID", "req-1")
	r.Header.Set("Authorization", "Bearer secret")
	w := serve(s, r)
	serve(s, httptest.NewRequest(http.MethodGet, "/healthz", nil))

	got := records(t, out)
	if len(got) != 1 {
		t.Fatalf("want one record, /healthz stays below info: %s", out)
	}
	rec := got[0]
	want := map[string]any{"msg": "request", "method": "GET", "path": "/data-types/ESt_2025/selection-lists", "query": "field=0104110", "status": 200.0, "bytes": float64(w.Body.Len()), "requestId": "req-1"}
	for k, v := range want {
		if rec[k] != v {
			t.Errorf("%s = %v, want %v", k, rec[k], v)
		}
	}
	if _, ok := rec["durationMs"].(float64); !ok {
		t.Errorf("durationMs: %v", rec["durationMs"])
	}
	if strings.Contains(out.String(), "secret") {
		t.Errorf("header in the log: %s", out)
	}
}

func TestHealthzLogsAtDebug(t *testing.T) {
	s, out := logged(&fakeERiC{}, slog.LevelDebug)
	serve(s, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if got := records(t, out); len(got) != 1 || got[0]["level"] != "DEBUG" || got[0]["status"] != 204.0 {
		t.Fatalf("%s", out)
	}
}

func TestServiceRecordsCarryTheRequestID(t *testing.T) {
	s, out := logged(&fakeERiC{err: errors.New("boom")}, slog.LevelInfo)
	r := httptest.NewRequest(http.MethodGet, "/version", nil)
	r.Header.Set("X-Request-ID", "req-2")
	serve(s, r)
	got := records(t, out)
	if len(got) != 2 || got[0]["msg"] != "eric" {
		t.Fatalf("%s", out)
	}
	for _, rec := range got {
		if rec["requestId"] != "req-2" {
			t.Errorf("record without the request ID: %v", rec)
		}
	}
}
