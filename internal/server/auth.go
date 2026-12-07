package server

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// MinTokenLength is the shortest API token accepted.
const MinTokenLength = 16

// LoadTokens collects the API tokens from a comma-separated list and from a file with one token per line, and turns
// down any that is empty, too short or not a plain run of visible characters.
func LoadTokens(list, file string) ([]string, error) {
	var tokens []string
	if list != "" {
		for i, t := range strings.Split(list, ",") {
			t = strings.TrimSpace(t)
			if err := checkToken(t); err != nil {
				return nil, fmt.Errorf("--api-tokens / ERIC_API_TOKENS, token %d: %w", i+1, err)
			}
			tokens = append(tokens, t)
		}
	}
	if file != "" {
		b, err := os.ReadFile(filepath.Clean(file))
		if err != nil {
			return nil, fmt.Errorf("--api-tokens-file / ERIC_API_TOKENS_FILE: %w", err)
		}
		found := false
		sc := bufio.NewScanner(bytes.NewReader(b))
		for line := 1; sc.Scan(); line++ {
			t := strings.TrimSpace(sc.Text())
			if t == "" {
				continue
			}
			if err := checkToken(t); err != nil {
				return nil, fmt.Errorf("--api-tokens-file / ERIC_API_TOKENS_FILE, line %d: %w", line, err)
			}
			tokens = append(tokens, t)
			found = true
		}
		if err := sc.Err(); err != nil {
			return nil, fmt.Errorf("--api-tokens-file / ERIC_API_TOKENS_FILE: %w", err)
		}
		if !found {
			return nil, fmt.Errorf("--api-tokens-file / ERIC_API_TOKENS_FILE: %s holds no token", file)
		}
	}
	return tokens, nil
}

func checkToken(t string) error {
	if t == "" {
		return errors.New("the token is empty")
	}
	for _, c := range t {
		if c <= ' ' || c > '~' {
			return errors.New("the token may only hold visible ASCII characters, no spaces")
		}
	}
	if len(t) < MinTokenLength {
		return fmt.Errorf("the token is shorter than %d characters", MinTokenLength)
	}
	return nil
}

// authenticate turns away every request except GET /healthz that lacks a configured bearer token or, with
// RequireClientCert, a verified TLS client certificate. Without either it lets everything through.
func (s *Server) authenticate(next http.Handler) http.Handler {
	if len(s.Tokens) == 0 && !s.RequireClientCert {
		return next
	}
	hashes := make([][sha256.Size]byte, len(s.Tokens))
	for i, t := range s.Tokens {
		hashes[i] = sha256.Sum256([]byte(t))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			next.ServeHTTP(w, r)
			return
		}
		if s.RequireClientCert && (r.TLS == nil || len(r.TLS.VerifiedChains) == 0) {
			s.unauthorized(w, "", "this endpoint needs a TLS client certificate")
			return
		}
		if len(hashes) > 0 {
			token, ok := bearer(r.Header.Get("Authorization"))
			if !ok {
				s.unauthorized(w, "", "this endpoint needs an Authorization: Bearer token")
				return
			}
			got := sha256.Sum256([]byte(token))
			match := 0
			for i := range hashes {
				match |= subtle.ConstantTimeCompare(got[:], hashes[i][:])
			}
			if match == 0 {
				s.unauthorized(w, "invalid_token", "the bearer token is not valid")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func bearer(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	return token, token != ""
}

// unauthorized answers 401. WWW-Authenticate names the bearer scheme only when tokens are in use: HTTP has no
// scheme for TLS client certificates.
func (s *Server) unauthorized(w http.ResponseWriter, code, msg string) {
	if len(s.Tokens) > 0 {
		challenge := `Bearer realm="eric-rest"`
		if code != "" {
			challenge += `, error="` + code + `"`
		}
		w.Header().Set("WWW-Authenticate", challenge)
	}
	writeError(w, http.StatusUnauthorized, msg)
}
