package export_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/export"
	"github.com/brenoniehues/oh-my-logs/internal/record"
	"github.com/brenoniehues/oh-my-logs/internal/timing"
)

func TestWriteHTMLCapsule_ContainsMetadataRecordsAndEscapesScript(t *testing.T) {
	t0 := time.Date(2026, 12, 2, 11, 30, 0, 0, time.UTC)
	records := []record.Record{
		{
			ID:            1,
			Timestamp:     t0,
			Delta:         42 * time.Millisecond,
			DeltaLevel:    uint8(timing.LevelAlert),
			HasDeltaLevel: true,
			Raw:           `[00:00:01.000] <err> mqtt: payload </script><script>alert(1)</script>`,
			Fields: map[string]string{
				"uptime":  "00:00:01.000",
				"level":   "err",
				"module":  "mqtt",
				"message": `payload </script><script>alert(1)</script>`,
			},
		},
		{
			ID:        2,
			Timestamp: t0.Add(10 * time.Millisecond),
			Raw:       `[00:00:01.010] <inf> net: {"temp_c":24.5}`,
			Fields: map[string]string{
				"uptime":       "00:00:01.010",
				"level":        "inf",
				"module":       "net",
				"message":      `{"temp_c":24.5}`,
				"_raw_message": `{"temp_c":24.5}`,
			},
		},
	}

	var buf bytes.Buffer
	err := export.WriteHTMLCapsule(&buf, records, export.HTMLOptions{
		Title:       "Bench Run",
		ProfileName: "Zephyr",
		Port:        "/tmp/oml-sim",
		Baud:        115200,
		ExportedAt:  t0,
		Bookmarks:   map[uint64]bool{1: true},
	})
	if err != nil {
		t.Fatalf("WriteHTMLCapsule: %v", err)
	}

	html := buf.String()
	if !strings.HasPrefix(html, "<!DOCTYPE html>") {
		t.Fatalf("missing DOCTYPE")
	}
	if !strings.Contains(html, "Bench Run") || !strings.Contains(html, "Zephyr") || !strings.Contains(html, "/tmp/oml-sim") {
		t.Errorf("missing metadata in HTML output")
	}
	// Verify </script> was JSON-escaped so it cannot break out of the inline script tag.
	if strings.Contains(html, "</script><script>alert(1)") {
		t.Fatalf("unescaped </script> tag found in HTML output")
	}
	if !strings.Contains(html, `"dl":3`) || !strings.Contains(html, `"bm":true`) {
		t.Errorf("expected frozen delta level and bookmark flag in embedded JSON")
	}
}
