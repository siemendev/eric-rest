// Command eric-rest validates, prints and sends ELSTER data sets through ERiC over HTTP, as described in
// api/openapi.yaml. It holds no taxpayer's credentials: the certificate comes with each request. What it brings
// itself is the operator's manufacturer ID (Hersteller-ID), which it puts into every data set.
//
// Every option is a flag or an environment variable; a flag wins.
//
//	--manufacturer-id    ERIC_MANUFACTURER_ID    your Hersteller-ID (required)
//	--listen             ERIC_LISTEN             listen address (:8080)
//	--lib-dir            ERIC_LIB_DIR            ERiC's lib directory (lib next to the executable)
//	--log-level          ERIC_LOG_LEVEL          lowest level of ERiC's log: trace, debug, info, warn or error (info)
//	--service-log-level  ERIC_SERVICE_LOG_LEVEL  lowest level of the service's own log: debug, info, warn or error (info)
//	--log-dir            ERIC_LOG_DIR            write ERiC's log to eric.log in this directory instead (unset)
//	--max-body           ERIC_MAX_BODY           largest request body, in bytes or with KB, MB or GB (32MB)
//
// ERIC_REST_LISTEN, the old name of ERIC_LISTEN, still works but is deprecated and goes away in 2.0; when both are
// set, ERIC_LISTEN wins.
package main

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/siemendev/eric-rest/internal/eric"
	"github.com/siemendev/eric-rest/internal/metrics"
	"github.com/siemendev/eric-rest/internal/server"
)

var version = "dev"

var manufacturerID = regexp.MustCompile(`^\d{5}$`)

func env(name, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	return fallback
}

func defaultLibDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "lib"
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Join(filepath.Dir(exe), "lib")
}

// ericPackage reads the forms package the build wrote next to the lib directory.
func ericPackage(libDir string) string {
	b, err := os.ReadFile(filepath.Join(filepath.Dir(filepath.Clean(libDir)), "ERIC_PACKAGE"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// listenAddr is ERIC_LISTEN, else the deprecated ERIC_REST_LISTEN, else :8080. deprecated tells whether
// ERIC_REST_LISTEN is set.
func listenAddr() (addr string, deprecated bool) {
	old := env("ERIC_REST_LISTEN", "")
	return env("ERIC_LISTEN", cmp.Or(old, ":8080")), old != ""
}

func parseServiceLevel(s string) (slog.Level, error) {
	var l slog.Level
	err := l.UnmarshalText([]byte(s))
	return l, err
}

func parseLevel(s string) (slog.Level, error) {
	if strings.EqualFold(s, "trace") {
		return eric.TraceLevel, nil
	}
	var l slog.Level
	err := l.UnmarshalText([]byte(s))
	return l, err
}

func main() {
	fs := flag.NewFlagSet("eric-rest", flag.ExitOnError)
	id := fs.String("manufacturer-id", env("ERIC_MANUFACTURER_ID", ""), "your ELSTER manufacturer ID (Hersteller-ID), env ERIC_MANUFACTURER_ID")
	defaultListen, deprecatedListen := listenAddr()
	listen := fs.String("listen", defaultListen, "listen address, env ERIC_LISTEN")
	libDir := fs.String("lib-dir", env("ERIC_LIB_DIR", defaultLibDir()), "directory with libericapi.so and plugins/, env ERIC_LIB_DIR")
	logLevel := fs.String("log-level", env("ERIC_LOG_LEVEL", "info"), "lowest level of ERiC's log (trace, debug, info, warn, error), env ERIC_LOG_LEVEL")
	serviceLogLevel := fs.String("service-log-level", env("ERIC_SERVICE_LOG_LEVEL", "info"), "lowest level of the service's own log (debug, info, warn, error), env ERIC_SERVICE_LOG_LEVEL")
	logDir := fs.String("log-dir", env("ERIC_LOG_DIR", ""), "write ERiC's log to eric.log in this directory instead of the service log, env ERIC_LOG_DIR")
	maxBody := fs.String("max-body", env("ERIC_MAX_BODY", server.FormatSize(server.DefaultMaxBody)), "largest request body, in bytes or with KB, MB or GB, env ERIC_MAX_BODY")
	showVersion := fs.Bool("version", false, "print the version and exit")
	_ = fs.Parse(os.Args[1:])

	if *showVersion {
		fmt.Println(version)
		return
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("logger", "eric-rest")
	serviceLevel, err := parseServiceLevel(*serviceLogLevel)
	if err != nil {
		log.Error("service log level", "err", err)
		os.Exit(2)
	}
	log = slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: serviceLevel})).With("logger", "eric-rest")
	if deprecatedListen {
		log.Warn("ERIC_REST_LISTEN is deprecated and goes away in 2.0; use ERIC_LISTEN, which wins when both are set")
	}
	if !manufacturerID.MatchString(*id) {
		log.Error("a manufacturer ID (Hersteller-ID, five digits) is required: --manufacturer-id or ERIC_MANUFACTURER_ID")
		os.Exit(2)
	}
	ericLevel, err := parseLevel(*logLevel)
	if err != nil {
		log.Error("log level", "err", err)
		os.Exit(2)
	}
	bodyLimit, err := server.ParseSize(*maxBody)
	if err != nil {
		log.Error("max body", "err", err)
		os.Exit(2)
	}
	if *logDir != "" {
		if err := os.MkdirAll(*logDir, 0o700); err != nil {
			log.Error("log dir", "err", err)
			os.Exit(1)
		}
	}
	ericLog := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: ericLevel})).With("logger", "eric")
	lib, err := eric.Open(*libDir, *logDir, ericLog)
	if err != nil {
		log.Error("open ERiC", "dir", *libDir, "err", err)
		os.Exit(1)
	}
	m := metrics.New()
	lib.Observe(m)

	srv := &http.Server{
		Addr: *listen,
		Handler: (&server.Server{
			ERiC:           lib,
			ManufacturerID: *id,
			ServiceVersion: version,
			Package:        ericPackage(*libDir),
			TmpDir:         os.TempDir(),
			Log:            log,
			MaxBody:        bodyLimit,
			Metrics:        m,
		}).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		stop()
		shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
		close(done)
	}()

	log.Info("listening", "addr", *listen, "version", version)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		lib.Close()
		log.Error("serve", "err", err)
		os.Exit(1)
	}
	<-done
	lib.Close()
}
