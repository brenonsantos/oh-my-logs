package record

import "time"

// Record is the generic, profile-agnostic data object produced by a parser.
// Fields contains named values extracted from a raw serial line.
// Raw preserves the original unmodified line.
type Record struct {
	ID            uint64
	Fields        map[string]string
	Raw           string
	Timestamp     time.Time
	Delta         time.Duration
	DeltaLevel    uint8 // frozen timing.Level classified at ingestion time
	HasDeltaLevel bool  // true once DeltaLevel has been classified
	IsMarker      bool
	MarkerNote    string
}

// NewRecord creates an empty Record with the given raw line.
func NewRecord(raw string) Record {
	return Record{
		Fields: make(map[string]string),
		Raw:    raw,
	}
}

// NewMarkerRecord creates a milestone marker record with a user note and timestamp.
func NewMarkerRecord(note string, ts time.Time) Record {
	timeStr := ts.Format("15:04:05.000")
	var displayMsg string
	if note != "" {
		displayMsg = "── 📌 MARKER [" + timeStr + "]: " + note + " ──"
	} else {
		displayMsg = "── 📌 MARKER [" + timeStr + "] ──"
	}
	return Record{
		Fields: map[string]string{
			"message": displayMsg,
			"level":   "MARK",
			"time":    timeStr,
			"raw":     displayMsg,
		},
		Raw:        displayMsg,
		Timestamp:  ts,
		IsMarker:   true,
		MarkerNote: note,
	}
}

// Get returns the value of a field, or an empty string if the field is absent.
func (r Record) Get(field string) string {
	return r.Fields[field]
}

// DecodedMessage returns the transformed summary if this record was processed
// by an external decoder, along with true. Otherwise returns "", false.
func (r Record) DecodedMessage() (string, bool) {
	if r.Fields == nil {
		return "", false
	}
	rawMsg := r.Fields["_raw_message"]
	msg := r.Fields["message"]
	if msg == "" {
		msg = r.Fields["msg"]
	}
	if rawMsg != "" && msg != "" && msg != rawMsg {
		return msg, true
	}
	return "", false
}

// Column describes a single display column in the TUI table.
type Column struct {
	Field  string            // the Record.Fields key to render
	Title  string            // the column header label
	Width  int               // fixed column width; 0 means flexible (fill remaining space)
	Style  string            // semantic style: "timestamp", "level", "identifier", "primary", "muted"
	Colors map[string]string // optional value -> color mapping (e.g. "ERROR" -> "red")
}

