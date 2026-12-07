package main

import (
	"log/slog"
	"testing"
)

func TestListenAddr(t *testing.T) {
	cases := []struct {
		name, current, old, want string
		deprecated               bool
	}{
		{"default", "", "", ":8080", false},
		{"new name", ":9000", "", ":9000", false},
		{"old name", "", ":9001", ":9001", true},
		{"new name wins", ":9000", ":9001", ":9000", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("ERIC_LISTEN", c.current)
			t.Setenv("ERIC_REST_LISTEN", c.old)
			addr, deprecated := listenAddr()
			if addr != c.want || deprecated != c.deprecated {
				t.Fatalf("%q %v, want %q %v", addr, deprecated, c.want, c.deprecated)
			}
		})
	}
}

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
