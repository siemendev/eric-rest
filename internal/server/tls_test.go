package server

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testCert struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func (c testCert) certPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.cert.Raw})
}

func (c testCert) keyPEM(t *testing.T) []byte {
	der, err := x509.MarshalECPrivateKey(c.key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
}

func (c testCert) tls(t *testing.T) tls.Certificate {
	kp, err := tls.X509KeyPair(c.certPEM(), c.keyPEM(t))
	if err != nil {
		t.Fatal(err)
	}
	return kp
}

// issue makes a certificate signed by parent, or a self-signed CA without one.
func issue(t *testing.T, name string, serial int64, parent *testCert) testCert {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
	}
	signer, signerKey := tmpl, key
	if parent == nil {
		tmpl.IsCA = true
		tmpl.BasicConstraintsValid = true
		tmpl.KeyUsage = x509.KeyUsageCertSign
	} else {
		signer, signerKey = parent.cert, parent.key
		tmpl.KeyUsage = x509.KeyUsageDigitalSignature
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}
		tmpl.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, signer, &key.PublicKey, signerKey)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testCert{cert: cert, key: key}
}

func write(t *testing.T, path string, b []byte, mod time.Time) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

type tlsFixture struct {
	ca, server, client, stranger testCert
	certFile, keyFile, caFile    string
}

func newTLSFixture(t *testing.T) *tlsFixture {
	dir := t.TempDir()
	ca := issue(t, "test CA", 1, nil)
	otherCA := issue(t, "other CA", 2, nil)
	f := &tlsFixture{
		ca:       ca,
		server:   issue(t, "server", 10, &ca),
		client:   issue(t, "client", 11, &ca),
		stranger: issue(t, "stranger", 12, &otherCA),
		certFile: filepath.Join(dir, "tls.crt"),
		keyFile:  filepath.Join(dir, "tls.key"),
		caFile:   filepath.Join(dir, "ca.crt"),
	}
	now := time.Now()
	write(t, f.certFile, f.server.certPEM(), now)
	write(t, f.keyFile, f.server.keyPEM(t), now)
	write(t, f.caFile, ca.certPEM(), now)
	return f
}

// start serves s over TLS on a loopback port and returns its base URL.
func start(t *testing.T, s *Server, cfg *tls.Config) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = srv.Serve(tls.NewListener(ln, cfg)) }()
	t.Cleanup(func() { _ = srv.Close() })
	return "https://" + ln.Addr().String()
}

func (f *tlsFixture) httpClient(t *testing.T, cert *testCert) *http.Client {
	roots := x509.NewCertPool()
	roots.AddCert(f.ca.cert)
	cfg := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	if cert != nil {
		kp := cert.tls(t)
		cfg.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &kp, nil }
	}
	return &http.Client{Transport: &http.Transport{TLSClientConfig: cfg}, Timeout: 5 * time.Second}
}

func get(c *http.Client, url, token string) (int, *tls.ConnectionState, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	return res.StatusCode, res.TLS, nil
}

func quiet() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestTLS(t *testing.T) {
	f := newTLSFixture(t)
	cfg, err := TLSConfig(f.certFile, f.keyFile, "", quiet())
	if err != nil {
		t.Fatal(err)
	}
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	url := start(t, s, cfg)

	status, state, err := get(f.httpClient(t, nil), url+"/openapi.yaml", "")
	if err != nil || status != 200 {
		t.Fatalf("%d %v", status, err)
	}
	if state.Version < tls.VersionTLS12 || state.PeerCertificates[0].SerialNumber.Int64() != 10 {
		t.Errorf("version %x, serial %v", state.Version, state.PeerCertificates[0].SerialNumber)
	}

	old := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, //nolint:gosec // only the protocol version is under test
		MaxVersion:         tls.VersionTLS11,
	}}}
	if _, _, err := get(old, url+"/healthz", ""); err == nil {
		t.Error("TLS 1.1 accepted")
	}
}

func TestMutualTLS(t *testing.T) {
	f := newTLSFixture(t)
	cfg, err := TLSConfig(f.certFile, f.keyFile, f.caFile, quiet())
	if err != nil {
		t.Fatal(err)
	}
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	s.RequireClientCert = true
	s.Tokens = []string{tokenA}
	url := start(t, s, cfg)

	anonymous, trusted, stranger := f.httpClient(t, nil), f.httpClient(t, &f.client), f.httpClient(t, &f.stranger)
	cases := []struct {
		name   string
		client *http.Client
		path   string
		token  string
		status int
	}{
		{"probe without certificate", anonymous, "/healthz", "", 204},
		{"no certificate", anonymous, "/openapi.yaml", tokenA, 401},
		{"certificate, no token", trusted, "/openapi.yaml", "", 401},
		{"certificate, wrong token", trusted, "/openapi.yaml", tokenB, 401},
		{"certificate and token", trusted, "/openapi.yaml", tokenA, 200},
		{"probe with certificate", trusted, "/healthz", "", 204},
	}
	for _, c := range cases {
		status, _, err := get(c.client, url+c.path, c.token)
		if err != nil || status != c.status {
			t.Errorf("%s: %d %v, want %d", c.name, status, err, c.status)
		}
	}
	if _, _, err := get(stranger, url+"/healthz", ""); err == nil {
		t.Error("a certificate from another CA got through the handshake")
	}
}

func TestCertificateReload(t *testing.T) {
	f := newTLSFixture(t)
	var logs bytes.Buffer
	cfg, err := TLSConfig(f.certFile, f.keyFile, "", slog.New(slog.NewJSONHandler(&logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s, _ := logged(&fakeERiC{}, slog.LevelInfo)
	url := start(t, s, cfg)
	serial := func() int64 {
		t.Helper()
		c := f.httpClient(t, nil)
		c.Transport.(*http.Transport).DisableKeepAlives = true
		_, state, err := get(c, url+"/healthz", "")
		if err != nil {
			t.Fatal(err)
		}
		return state.PeerCertificates[0].SerialNumber.Int64()
	}
	if got := serial(); got != 10 {
		t.Fatalf("serial %d", got)
	}

	next := issue(t, "server", 20, &f.ca)
	later := time.Now().Add(time.Minute)
	write(t, f.certFile, next.certPEM(), later)
	if got := serial(); got != 10 {
		t.Errorf("serial %d while the key does not match yet", got)
	}
	if !strings.Contains(logs.String(), "not reloaded") {
		t.Errorf("mismatch not logged: %s", logs.String())
	}
	write(t, f.keyFile, next.keyPEM(t), later)
	if got := serial(); got != 20 {
		t.Errorf("serial %d after the rotation", got)
	}
	if !strings.Contains(logs.String(), `"TLS certificate reloaded"`) {
		t.Errorf("reload not logged: %s", logs.String())
	}
}

func TestTLSConfigValidation(t *testing.T) {
	f := newTLSFixture(t)
	empty := filepath.Join(t.TempDir(), "empty.pem")
	write(t, empty, []byte("no PEM here\n"), time.Now())
	if cfg, err := TLSConfig("", "", "", quiet()); cfg != nil || err != nil {
		t.Errorf("unset: %v %v", cfg, err)
	}
	bad := map[string][3]string{
		"client CA without certificate": {"", "", f.caFile},
		"certificate without key":       {f.certFile, "", ""},
		"key without certificate":       {"", f.keyFile, ""},
		"missing certificate":           {f.certFile + ".missing", f.keyFile, ""},
		"key does not match":            {f.caFile, f.keyFile, ""},
		"client CA missing":             {f.certFile, f.keyFile, f.caFile + ".missing"},
		"client CA without PEM":         {f.certFile, f.keyFile, empty},
	}
	for name, in := range bad {
		if _, err := TLSConfig(in[0], in[1], in[2], quiet()); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
