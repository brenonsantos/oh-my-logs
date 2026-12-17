package mcp

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/record"
)

func TestFormatRecordAndSearch_IncludeDecodedPayload(t *testing.T) {
	rec := record.Record{
		ID:        7,
		Timestamp: time.Date(2026, 12, 17, 18, 0, 0, 0, time.UTC),
		Raw:       "[00:01:02.000] <inf> proto: HEX:AA550102",
		Fields: map[string]string{
			"level":        "inf",
			"module":       "proto",
			"_raw_message": "HEX:AA550102",
			"message":      "sensor_frame (temp=24.5C, battery_mv=3310)",
		},
	}

	formatted := formatRecord(rec)
	if !strings.Contains(formatted, "HEX:AA550102") {
		t.Fatalf("expected raw line in formatted output, got %q", formatted)
	}
	if !strings.Contains(formatted, "\n  ↳ sensor_frame (temp=24.5C, battery_mv=3310)") {
		t.Fatalf("expected decoded payload in formatted output, got %q", formatted)
	}

	// Verify recordMatchesPattern matches decoded payload for both substring and regex.
	if !recordMatchesPattern(rec, nil, "battery_mv=3310") {
		t.Errorf("expected substring match on decoded payload")
	}
	if !recordMatchesPattern(rec, regexp.MustCompile(`temp=24\.\dC`), "") {
		t.Errorf("expected regex match on decoded payload")
	}

	// Verify get_recent_logs and search_logs surface the decoded line via ToolHandler.
	sess := &Session{buffer: record.NewBuffer(64)}
	sess.buffer.Add(rec)
	handler := NewToolHandler(sess, nil)

	recentRes := handler.Execute("get_recent_logs", json.RawMessage(`{"limit":10}`))
	if recentRes.IsError || len(recentRes.Content) == 0 || !strings.Contains(recentRes.Content[0].Text, "↳ sensor_frame") {
		t.Fatalf("get_recent_logs did not include decoded payload: %+v", recentRes)
	}

	searchRes := handler.Execute("search_logs", json.RawMessage(`{"query":"battery_mv=3310"}`))
	if searchRes.IsError || len(searchRes.Content) == 0 || !strings.Contains(searchRes.Content[0].Text, "↳ sensor_frame") {
		t.Fatalf("search_logs did not match/return decoded payload: %+v", searchRes)
	}
}
