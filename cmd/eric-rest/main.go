// Command eric-rest validates, prints and sends ELSTER data sets through ERiC over HTTP, as described in
// api/openapi.yaml. It holds no taxpayer's credentials: the certificate comes with each request. What it brings
// itself is the operator's manufacturer ID (Hersteller-ID), which it puts into every data set.
//
// Every option is a flag or an environment variable; a flag wins.
//
//	--manufacturer-id  ERIC_MANUFACTURER_ID  your Hersteller-ID (required)
//	--listen           ERIC_REST_LISTEN      listen address (:8080)
//	--lib-dir          ERIC_LIB_DIR          ERiC's lib directory (lib next to the executable)
//	--log-level        ERIC_LOG_LEVEL        lowest level of ERiC's log: trace, debug, info, warn or error (info)
//	--log-dir          ERIC_LOG_DIR          write ERiC's log to eric.log in this directory instead (unset)
//	--max-body         ERIC_MAX_BODY         largest request body, in bytes or with KB, MB or GB (32MB)
package main

import (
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
	listen := fs.String("listen", env("ERIC_REST_LISTEN", ":8080"), "listen address, env ERIC_REST_LISTEN")
	libDir := fs.String("lib-dir", env("ERIC_LIB_DIR", defaultLibDir()), "directory with libericapi.so and plugins/, env ERIC_LIB_DIR")
	logLevel := fs.String("log-level", env("ERIC_LOG_LEVEL", "info"), "lowest level of ERiC's log (trace, debug, info, warn, error), env ERIC_LOG_LEVEL")
	logDir := fs.String("log-dir", env("ERIC_LOG_DIR", ""), "write ERiC's log to eric.log in this directory instead of the service log, env ERIC_LOG_DIR")
	maxBody := fs.String("max-body", env("ERIC_MAX_BODY", server.FormatSize(server.DefaultMaxBody)), "largest request body, in bytes or with KB, MB or GB, env ERIC_MAX_BODY")
	showVersion := fs.Bool("version", false, "print the version and exit")
	_ = fs.Parse(os.Args[1:])

	if *showVersion {
		fmt.Println(version)
		return
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("logger", "eric-rest")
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
