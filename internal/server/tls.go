package server

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// TLSConfig builds the server's TLS configuration: nil without certificate and key. The certificate is read again
// whenever the certificate or key file changes, so a rotation needs no restart. With clientCA, a PEM bundle, client
// certificates are verified against it; requiring one is up to Server.RequireClientCert, so GET /healthz stays open
// to probes without one.
func TLSConfig(certFile, keyFile, clientCA string, log *slog.Logger) (*tls.Config, error) {
	if certFile == "" && keyFile == "" {
		if clientCA != "" {
			return nil, errors.New("--tls-client-ca / ERIC_TLS_CLIENT_CA needs --tls-cert and --tls-key")
		}
		return nil, nil
	}
	if certFile == "" || keyFile == "" {
		return nil, errors.New("--tls-cert / ERIC_TLS_CERT and --tls-key / ERIC_TLS_KEY go together")
	}
	kp := &keyPair{certFile: certFile, keyFile: keyFile, log: log}
	if err := kp.reload(); err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: kp.get,
	}
	if clientCA != "" {
		pem, err := os.ReadFile(filepath.Clean(clientCA))
		if err != nil {
			return nil, fmt.Errorf("--tls-client-ca / ERIC_TLS_CLIENT_CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("--tls-client-ca / ERIC_TLS_CLIENT_CA: %s holds no PEM certificate", clientCA)
		}
		cfg.ClientCAs = pool
		cfg.ClientAuth = tls.VerifyClientCertIfGiven
	}
	return cfg, nil
}

type keyPair struct {
	certFile, keyFile string
	log               *slog.Logger

	mu              sync.Mutex
	cert            *tls.Certificate
	certMod, keyMod time.Time
}

func (kp *keyPair) get(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	kp.mu.Lock()
	defer kp.mu.Unlock()
	certMod, keyMod, err := kp.modTimes()
	if err == nil && (!certMod.Equal(kp.certMod) || !keyMod.Equal(kp.keyMod)) {
		err = kp.load(certMod, keyMod)
		if err == nil {
			kp.log.Info("TLS certificate reloaded", "cert", kp.certFile)
		}
	}
	if err != nil {
		kp.log.Warn("TLS certificate not reloaded, keeping the previous one", "cert", kp.certFile, "err", err)
		// Remember the attempt so a broken file is not retried on every handshake.
		kp.certMod, kp.keyMod = certMod, keyMod
	}
	return kp.cert, nil
}

func (kp *keyPair) reload() error {
	certMod, keyMod, err := kp.modTimes()
	if err != nil {
		return err
	}
	return kp.load(certMod, keyMod)
}

func (kp *keyPair) modTimes() (cert, key time.Time, err error) {
	ci, err := os.Stat(kp.certFile)
	if err != nil {
		return cert, key, fmt.Errorf("--tls-cert / ERIC_TLS_CERT: %w", err)
	}
	ki, err := os.Stat(kp.keyFile)
	if err != nil {
		return cert, key, fmt.Errorf("--tls-key / ERIC_TLS_KEY: %w", err)
	}
	return ci.ModTime(), ki.ModTime(), nil
}

func (kp *keyPair) load(certMod, keyMod time.Time) error {
	c, err := tls.LoadX509KeyPair(kp.certFile, kp.keyFile)
	if err != nil {
		return fmt.Errorf("TLS certificate and key: %w", err)
	}
	kp.cert, kp.certMod, kp.keyMod = &c, certMod, keyMod
	return nil
}
