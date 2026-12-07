package main

import (
	"log/slog"
	"testing"
)

func TestParseServiceLevel(t *testing.T) {
	for in, want := range map[string]slog.Level{"debug": slog.LevelDebug, "info": slog.LevelInfo, "WARN": slog.LevelWarn, "error": slog.LevelError} {
		if got, err := parseServiceLevel(in); err != nil || got != want {
			t.Errorf("%s: %v %v", in, got, err)
		}
	}
	for _, in := range []string{"trace", "loud", ""} {
		if _, err := parseServiceLevel(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}
