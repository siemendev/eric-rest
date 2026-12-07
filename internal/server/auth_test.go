package server

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/siemendev/eric-rest/internal/metrics"
)

const (
	tokenA = "alpha-token-0123456789"
	tokenB = "bravo-token-0123456789"
)

func withToken(r *http.Request, token string) *http.Request {
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	return r
}

func TestTokens(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	s.Tokens = []string{tokenA, tokenB}
	cases := []struct {
		name, header string
		status       int
		challenge    string
	}{
		{"missing", "", 401, `Bearer realm="eric-rest"`},
		{"other scheme", "Basic " + tokenA, 401, `Bearer realm="eric-rest"`},
		{"empty bearer", "Bearer ", 401, `Bearer realm="eric-rest"`},
		{"wrong", "Bearer " + tokenA + "x", 401, `Bearer realm="eric-rest", error="invalid_token"`},
		{"prefix", "Bearer " + tokenA[:len(tokenA)-1], 401, `Bearer realm="eric-rest", error="invalid_token"`},
		{"first", "Bearer " + tokenA, 200, ""},
		{"second, for rotation", "Bearer " + tokenB, 200, ""},
		{"scheme in lower case", "bearer " + tokenA, 200, ""},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil)
		if c.header != "" {
			r.Header.Set("Authorization", c.header)
		}
		w := serve(s, r)
		if w.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.status)
		}
		if got := w.Header().Get("WWW-Authenticate"); got != c.challenge {
			t.Errorf("%s: WWW-Authenticate %q, want %q", c.name, got, c.challenge)
		}
		if c.status == 401 {
			var body map[string]any
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["detail"] == "" {
				t.Errorf("%s: body %s", c.name, w.Body)
			}
		}
	}
}

func TestTokensGuardEveryEndpointButHealthz(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	s.Tokens = []string{tokenA}
	for _, target := range []string{"/version", "/states", "/no-such-endpoint", "/healthz/", "//healthz"} {
		if w := serve(s, httptest.NewRequest(http.MethodGet, target, nil)); w.Code != 401 {
			t.Errorf("GET %s: %d", target, w.Code)
		}
	}
	for _, target := range []string{"/data-sets/validate", "/healthz"} {
		if w := serve(s, httptest.NewRequest(http.MethodPost, target, strings.NewReader("{}"))); w.Code != 401 {
			t.Errorf("POST %s: %d", target, w.Code)
		}
	}
	for _, m := range []string{http.MethodGet, http.MethodHead} {
		if w := serve(s, httptest.NewRequest(m, "/healthz", nil)); w.Code != 204 {
			t.Errorf("%s /healthz: %d", m, w.Code)
		}
	}
}

func TestNoAuthByDefault(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	if w := serve(s, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil)); w.Code != 200 {
		t.Fatalf("%d", w.Code)
	}
}

func TestUnauthorizedIsLoggedWithoutTheToken(t *testing.T) {
	s, out := logged(&fakeERiC{}, slog.LevelInfo)
	s.Tokens = []string{tokenA}
	r := withToken(httptest.NewRequest(http.MethodGet, "/version", nil), tokenB)
	r.Header.Set("X-Request-ID", "req-401")
	w := serve(s, r)
	if w.Header().Get("X-Request-ID") != "req-401" {
		t.Errorf("no request ID on the 401")
	}
	got := records(t, out)
	if len(got) != 1 || got[0]["status"] != 401.0 || got[0]["requestId"] != "req-401" {
		t.Fatalf("%s", out)
	}
	if strings.Contains(out.String(), tokenA) || strings.Contains(out.String(), tokenB) || strings.Contains(out.String(), "Bearer") {
		t.Errorf("token in the log: %s", out)
	}
}

func TestRequireClientCertWithoutTLS(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	s.RequireClientCert = true
	w := serve(s, httptest.NewRequest(http.MethodGet, "/version", nil))
	if w.Code != 401 || w.Header().Get("WWW-Authenticate") != "" {
		t.Errorf("%d %q", w.Code, w.Header().Get("WWW-Authenticate"))
	}
	if w := serve(s, httptest.NewRequest(http.MethodGet, "/healthz", nil)); w.Code != 204 {
		t.Errorf("/healthz: %d", w.Code)
	}
}

func TestLoadTokens(t *testing.T) {
	dir := t.TempDir()
	file := func(content string) string {
		f, err := os.CreateTemp(dir, "tokens")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(content); err != nil {
			t.Fatal(err)
		}
		return f.Name()
	}

	got, err := LoadTokens(" "+tokenA+" , "+tokenB, file("\n"+tokenB+"\r\n\n  "+tokenA+"  \n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{tokenA, tokenB, tokenB, tokenA}; strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, err := LoadTokens("", ""); err != nil || len(got) != 0 {
		t.Errorf("unset: %q %v", got, err)
	}

	bad := map[string][2]string{
		"empty in list":       {tokenA + ",", ""},
		"blank in list":       {tokenA + ", ,", ""},
		"short":               {"short", ""},
		"space inside":        {"alpha token 0123456789", ""},
		"non-ASCII":           {"älpha-token-0123456789", ""},
		"short in file":       {"", file(tokenA + "\nshort\n")},
		"empty file":          {"", file("\n \n")},
		"missing file":        {"", filepath.Join(dir, "missing")},
		"control in file":     {"", file("alpha-token-01234\x0156789\n")},
		"good list, bad file": {tokenA, file("")},
	}
	for name, in := range bad {
		if _, err := LoadTokens(in[0], in[1]); err == nil {
			t.Errorf("%s: accepted", name)
		} else if strings.Contains(err.Error(), "0123") {
			t.Errorf("%s: the error quotes the token: %v", name, err)
		}
	}
}

func TestTokensGuardMetricsAndCountTheRoute(t *testing.T) {
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	s.Tokens = []string{tokenA}
	s.Metrics = metrics.New()
	if w := serve(s, httptest.NewRequest(http.MethodGet, "/metrics", nil)); w.Code != 401 {
		t.Fatalf("GET /metrics without token: %d", w.Code)
	}
	w := serve(s, withToken(httptest.NewRequest(http.MethodGet, "/metrics", nil), tokenA))
	if w.Code != 200 {
		t.Fatalf("GET /metrics with token: %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), `route="/metrics",status="401"`) {
		t.Errorf("the 401 is not counted under its route:\n%s", w.Body)
	}
}
