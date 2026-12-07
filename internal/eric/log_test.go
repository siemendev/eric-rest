package eric

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestForwardParsesEricLog(t *testing.T) {
	var out bytes.Buffer
	s := &logStream{log: slog.New(slog.NewJSONHandler(&out, &slog.HandlerOptions{Level: slog.LevelInfo}))}
	s.forward(strings.NewReader(strings.Join([]string{
		`2026-12-07 08:56:31,550365[0x0000000002bd9f80]  INFO: Version der ERiC Kernbibliotheken: 45, 2, 4, 0`,
		`2026-12-07 08:56:31,550487[0x0000000002bd9f80] DEBUG: hidden`,
		`2026-12-07 08:56:31,551291[0x0000000002bd9f80] ERROR: first`,
		`second`,
	}, "\n")))

	var got []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatal(err)
		}
		got = append(got, m)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 records, got %d: %s", len(got), out.String())
	}
	if got[0]["msg"] != "Version der ERiC Kernbibliotheken: 45, 2, 4, 0" || got[0]["level"] != "INFO" {
		t.Errorf("first record: %v", got[0])
	}
	if got[1]["msg"] != "first\nsecond" || got[1]["level"] != "ERROR" {
		t.Errorf("continuation: %v", got[1])
	}
	if !strings.HasPrefix(got[0]["time"].(string), "2026-12-07T08:56:31.550365") {
		t.Errorf("time: %v", got[0]["time"])
	}
}
