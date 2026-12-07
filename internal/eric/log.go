package eric

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
	"time"
)

// TraceLevel is the slog level of ERiC's TRACE messages, below slog.LevelDebug.
const TraceLevel = slog.LevelDebug - 4

// logStream forwards ERiC's log to a slog.Logger. While it holds, records wait for the replay of eric.log so the
// stream keeps ERiC's order.
type logStream struct {
	log     *slog.Logger
	holding bool
	held    []slog.Record
}

func (s *logStream) callback(category *byte, level int32, message *byte, _ uintptr) {
	l := ericLevel(level)
	if !s.log.Enabled(context.Background(), l) {
		return
	}
	r := slog.NewRecord(time.Now(), l, strings.TrimRight(goString(message), "\r\n"), 0)
	r.AddAttrs(slog.String("category", goString(category)))
	if s.holding {
		s.held = append(s.held, r)
		return
	}
	_ = s.log.Handler().Handle(context.Background(), r)
}

// replay forwards the eric.log in dir, removes dir and releases what was held meanwhile.
func (s *logStream) replay(dir string) {
	if s == nil {
		return
	}
	if f, err := os.OpenInRoot(dir, "eric.log"); err == nil {
		s.forward(f)
		_ = f.Close()
	}
	_ = os.RemoveAll(dir)
	for _, r := range s.held {
		_ = s.log.Handler().Handle(context.Background(), r)
	}
	s.held, s.holding = nil, false
}

// 2026-12-07 08:56:31,547366[0x0000000002bd9f80]  INFO: message
var logLine = regexp.MustCompile(`^(\d{4}-\d\d-\d\d \d\d:\d\d:\d\d,\d{6})\[0x[0-9a-fA-F]+\]\s+([A-Z]+):\s?(.*)$`)

func (s *logStream) forward(r io.Reader) {
	var pending *slog.Record
	flush := func() {
		if pending != nil && s.log.Enabled(context.Background(), pending.Level) {
			_ = s.log.Handler().Handle(context.Background(), *pending)
		}
		pending = nil
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		m := logLine.FindStringSubmatch(line)
		if m == nil {
			if pending != nil {
				pending.Message += "\n" + line
			}
			continue
		}
		flush()
		t, err := time.ParseInLocation("2006-01-02 15:04:05,000000", m[1], time.Local)
		if err != nil {
			t = time.Now()
		}
		r := slog.NewRecord(t, fileLevel(m[2]), strings.TrimRight(m[3], " "), 0)
		pending = &r
	}
	flush()
}

func ericLevel(level int32) slog.Level {
	switch level {
	case 4:
		return slog.LevelError
	case 3:
		return slog.LevelWarn
	case 2:
		return slog.LevelInfo
	case 1:
		return slog.LevelDebug
	default:
		return TraceLevel
	}
}

func fileLevel(name string) slog.Level {
	switch name {
	case "ERROR", "FATAL":
		return slog.LevelError
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "INFO":
		return slog.LevelInfo
	case "DEBUG":
		return slog.LevelDebug
	default:
		return TraceLevel
	}
}
