package export

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/record"
	"github.com/brenoniehues/oh-my-logs/internal/timing"
)

//go:embed capsule.html
var capsuleHTML string

var capsuleTmpl = template.Must(template.New("capsule").Parse(capsuleHTML))

// HTMLOptions provides session metadata displayed in the exported HTML Capsule header.
type HTMLOptions struct {
	Title       string
	ProfileName string
	Port        string
	Baud        int
	ExportedAt  time.Time
	Bookmarks   map[uint64]bool
}

type htmlRow struct {
	ID         uint64 `json:"id"`
	Time       string `json:"t,omitempty"`
	Uptime     string `json:"u,omitempty"`
	Delta      string `json:"d,omitempty"`
	DeltaLevel uint8  `json:"dl,omitempty"`
	Level      string `json:"l,omitempty"`
	Module     string `json:"m,omitempty"`
	Message    string `json:"msg"`
	Decoded    string `json:"dec,omitempty"`
	Raw        string `json:"raw"`
	Bookmarked bool   `json:"bm,omitempty"`
	IsMarker   bool   `json:"mk,omitempty"`
}

type htmlMeta struct {
	Title       string `json:"title"`
	ProfileName string `json:"profile"`
	Port        string `json:"port"`
	Baud        int    `json:"baud"`
	ExportedAt  string `json:"exported_at"`
	Total       int    `json:"total"`
}

// WriteHTMLCapsule writes a self-contained, 100% offline interactive HTML log
// viewer ("Log Capsule") containing all records and metadata to w.
func WriteHTMLCapsule(w io.Writer, records []record.Record, opts HTMLOptions) error {
	exportedAt := opts.ExportedAt
	if exportedAt.IsZero() {
		exportedAt = time.Now()
	}
	title := strings.TrimSpace(opts.Title)
	if title == "" {
		title = "oh-my-logs — Log Capsule"
	}
	profile := strings.TrimSpace(opts.ProfileName)
	if profile == "" {
		profile = "Raw"
	}

	rows := make([]htmlRow, 0, len(records))
	for _, r := range records {
		timeStr := ""
		if !r.Timestamp.IsZero() {
			timeStr = r.Timestamp.Format("15:04:05.000")
		} else if ts := r.Get("time"); ts != "" {
			timeStr = ts
		}
		deltaStr := ""
		if r.Delta > 0 {
			deltaStr = timing.FormatDelta(r.Delta)
		} else if d := r.Get("_delta"); d != "" && d != "---" {
			deltaStr = d
		}
		var dl uint8
		if r.HasDeltaLevel {
			dl = r.DeltaLevel
		}
		msg := r.Get("message")
		if msg == "" {
			msg = r.Raw
		}
		dec, _ := r.DecodedMessage()
		rows = append(rows, htmlRow{
			ID:         r.ID,
			Time:       timeStr,
			Uptime:     r.Get("uptime"),
			Delta:      deltaStr,
			DeltaLevel: dl,
			Level:      strings.ToLower(strings.TrimSpace(r.Get("level"))),
			Module:     r.Get("module"),
			Message:    msg,
			Decoded:    dec,
			Raw:        r.Raw,
			Bookmarked: opts.Bookmarks != nil && opts.Bookmarks[r.ID],
			IsMarker:   r.IsMarker,
		})
	}

	meta := htmlMeta{
		Title:       title,
		ProfileName: profile,
		Port:        opts.Port,
		Baud:        opts.Baud,
		ExportedAt:  exportedAt.Format("2006-01-02 15:04:05"),
		Total:       len(rows),
	}

	// json.Marshal escapes <, >, and & as \u003c, \u003e, \u0026 by default,
	// preventing </script> injection inside inline <script> blocks.
	rowsJSON, err := json.Marshal(rows)
	if err != nil {
		return fmt.Errorf("export html: marshal rows: %w", err)
	}
	metaJSON, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("export html: marshal meta: %w", err)
	}

	return capsuleTmpl.Execute(w, struct {
		Title    string
		MetaJSON template.JS
		RowsJSON template.JS
	}{
		Title:    title,
		MetaJSON: template.JS(metaJSON),
		RowsJSON: template.JS(rowsJSON),
	})
}
