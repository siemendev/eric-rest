package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// successors names the routes that replace the deprecated route a request matched, by its mux pattern; nil for
// a current route.
func successors(r *http.Request, pattern string) []string {
	switch pattern {
	case "POST /process":
		return []string{"/data-sets/validate", "/data-sets/send"}
	case "POST /check":
		return []string{"/identifiers/check"}
	case "POST /tax-numbers":
		return []string{"/tax-numbers/convert"}
	case "GET /tax-offices/states":
		return []string{"/states"}
	case "GET /tax-offices":
		q := r.URL.Query()
		if state := strings.TrimSpace(q.Get("state")); state != "" {
			return []string{"/states/" + url.PathEscape(state) + "/tax-offices"}
		}
		if test, _ := strconv.ParseBool(q.Get("test")); test {
			return []string{"/test-tax-offices"}
		}
		return []string{"/states", "/test-tax-offices"}
	case "GET /selection-lists/{dataTypeVersion}":
		next := "/data-types/" + url.PathEscape(strings.TrimPrefix(r.URL.Path, "/selection-lists/")) + "/selection-lists"
		if field := r.URL.Query().Get("field"); field != "" {
			next += "?field=" + url.QueryEscape(field)
		}
		return []string{next}
	case "POST /certificate":
		return []string{"/certificates/inspect"}
	case "POST /decrypt":
		return []string{"/data-retrieval/decrypt"}
	}
	return nil
}

// deprecatedSince is 2026-12-07, when the 1.0 routes got their successors, as an RFC 9745 date.
const deprecatedSince = "@1796601600"

// deprecate marks the answer to a deprecated route as such (RFC 9745) and links its successors (RFC 8594).
func (s *Server) deprecate(w http.ResponseWriter, r *http.Request, pattern string) {
	next := successors(r, pattern)
	if next == nil {
		return
	}
	links := make([]string, len(next))
	for i, n := range next {
		links[i] = "<" + n + `>; rel="successor-version"`
	}
	w.Header().Set("Deprecation", deprecatedSince)
	w.Header().Set("Link", strings.Join(links, ", "))
	s.log(r.Context()).Debug("deprecated route", "route", pattern, "successor", next[0])
}
