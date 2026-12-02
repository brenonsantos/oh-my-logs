package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brenoniehues/oh-my-logs/internal/game"
	"github.com/brenoniehues/oh-my-logs/internal/parser"
	"github.com/brenoniehues/oh-my-logs/internal/record"
	"github.com/brenoniehues/oh-my-logs/internal/serial"
	"github.com/brenoniehues/oh-my-logs/internal/timing"
	tea "github.com/charmbracelet/bubbletea"
)

const maxLineBatchSize = 128

// listenToSource returns a command that waits for the next line from the source
// and non-blockingly drains up to maxLineBatchSize already-buffered lines into
// a single lineBatchMsg so high-throughput bursts don't saturate Bubble Tea.
func listenToSource(src serial.Source) tea.Cmd {
	if src == nil {
		return nil
	}
	return func() tea.Msg {
		defer func() {
			_ = recover()
		}()
		linesCh := src.Lines()
		if linesCh == nil {
			return ConnStateMsg{State: ConnDisconnected, Detail: "source closed"}
		}
		line, ok := <-linesCh
		if !ok {
			return ConnStateMsg{State: ConnDisconnected, Detail: "source closed"}
		}
		batch := make([]string, 1, 16)
		batch[0] = line
		for len(batch) < maxLineBatchSize {
			select {
			case next, ok := <-linesCh:
				if !ok {
					return lineBatchMsg(batch)
				}
				batch = append(batch, next)
			default:
				return lineBatchMsg(batch)
			}
		}
		return lineBatchMsg(batch)
	}
}

// listenToSourceErrors returns a command that reads the next error from the source.
func listenToSourceErrors(src serial.Source) tea.Cmd {
	if src == nil {
		return nil
	}
	return func() tea.Msg {
		defer func() {
			_ = recover()
		}()
		errsCh := src.Errors()
		if errsCh == nil {
			return nil
		}
		err, ok := <-errsCh
		if !ok {
			return nil
		}
		return ErrorMsg{Err: err}
	}
}

// lineMsg is an internal message carrying a raw line from the source.
type lineMsg string

// lineBatchMsg carries a batch of raw lines drained from the source in one tick.
type lineBatchMsg []string

// sourceReadyMsg is sent when a new serial connection has been established.
type sourceReadyMsg struct {
	source serial.Source
	port   string
}

const reconnectInterval = 750 * time.Millisecond

type reconnectTickMsg struct{}
type reconnectFailedMsg struct {
	reason string
}

func scheduleReconnectTick() tea.Cmd {
	return tea.Tick(reconnectInterval, func(t time.Time) tea.Msg {
		return reconnectTickMsg{}
	})
}

func tryReconnectCmd(cfg serial.Config) tea.Cmd {
	return func() tea.Msg {
		ports, err := serial.ListPorts()
		if err != nil {
			return reconnectFailedMsg{reason: fmt.Sprintf("Error scanning serial ports: %v", err)}
		}
		candidate := serial.MatchCandidatePort(cfg.Port, ports)
		if candidate == "" {
			return reconnectFailedMsg{
				reason: fmt.Sprintf("Device disconnected — auto-reconnecting (waiting for %s)", cfg.Port),
			}
		}

		candidateCfg := cfg
		candidateCfg.Port = candidate
		src, err := serial.NewSerialSource(candidateCfg)
		if err != nil {
			return reconnectFailedMsg{
				reason: fmt.Sprintf("Detected %s — waiting for device to become ready…", candidate),
			}
		}
		return sourceReadyMsg{source: src, port: candidate}
	}
}

// tryRestartProcessCmd restarts an external command process as the active source.
func tryRestartProcessCmd(command string) tea.Cmd {
	return func() tea.Msg {
		src, err := serial.NewProcessSource(command)
		if err != nil {
			return reconnectFailedMsg{
				reason: fmt.Sprintf("Failed to run %q: %v", command, err),
			}
		}
		return sourceReadyMsg{source: src, port: command}
	}
}

// connectCmd opens a new SerialSource asynchronously and returns a
// sourceReadyMsg on success or an ErrorMsg on failure.
func connectCmd(cfg serial.Config) tea.Cmd {
	return func() tea.Msg {
		src, err := serial.NewSerialSource(cfg)
		if err != nil {
			return ErrorMsg{Err: fmt.Errorf("connect %s: %w", cfg.Port, err)}
		}
		return sourceReadyMsg{source: src, port: cfg.Port}
	}
}

// disconnect explicitly closes the active serial port and halts auto-reconnect,
// disconnect explicitly closes the active serial port and halts auto-reconnect,
// freeing the hardware port for external flashing tools without quitting the app.
func (m Model) disconnect() (Model, tea.Cmd) {
	if m.isFileSource {
		m.message = "Replay of offline log file — cannot disconnect"
		return m, nil
	}
	if m.connState == ConnDisconnected && m.source == nil && !m.reconnecting {
		m.manualDisconnect = true
		m.message = "Already disconnected"
		return m, nil
	}
	m.manualDisconnect = true
	m.reconnecting = false
	if m.source != nil {
		m.source.Stop()
		m.source = nil
	}
	m.connState = ConnDisconnected
	m.connDetail = "Disconnected manually"
	if m.isProcessSource {
		m.message = "Process stopped (r to restart)"
	} else if m.isPipeSource {
		m.message = "Input stream stopped"
	} else if m.serialCfg.Port != "" {
		m.message = fmt.Sprintf("Disconnected from %s — port released (r to reconnect)", m.serialCfg.Port)
	} else {
		m.message = "Disconnected — port released (r to reconnect)"
	}
	m.syncSharedState()
	return m, nil
}

// Update is the Bubble Tea update function.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	// ── Terminal resize ──────────────────────────────────────────────────────
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.recalcLayout()
		m.clampScroll()
		m.clampScrollX()
		if m.mode == modeFilePicker {
			m.filePicker.SetHeight(m.filePickerHeight())
		}
		return m, nil

	case txSuggestMsg:
		if m.mode == modeTXInput {
			m.txPreview = msg.preview
			if msg.err == nil && len(msg.suggestions) > 0 {
				m.txSuggestions = msg.suggestions
				if m.txSuggestionIdx < 0 || m.txSuggestionIdx >= len(msg.suggestions) {
					m.txSuggestionIdx = 0
				}
				m.clampTXSuggestionOffset()
			} else {
				m.txSuggestions = nil
				m.txSuggestionIdx = -1
				m.txSuggestionOffset = 0
			}
		}
		return m, nil

	// ── New line(s) from source ──────────────────────────────────────────────
	case lineMsg:
		m.processIncomingLine(string(msg))
		if m.connState == ConnConnected && m.source != nil {
			return m, listenToSource(m.source)
		}
		return m, nil

	case lineBatchMsg:
		for _, rawStr := range msg {
			m.processIncomingLine(rawStr)
		}
		if m.connState == ConnConnected && m.source != nil {
			return m, listenToSource(m.source)
		}
		return m, nil

	case shellWriteErrMsg:
		if msg.err != nil {
			m.message = fmt.Sprintf("Shell TX failed: %v", msg.err)
		}
		return m, nil

	case pollTickMsg:
		return m.handlePollTick(msg)


	// ── Log save completed ───────────────────────────────────────────────────
	case LogSavedMsg:
		if msg.Err != nil {
			m.message = fmt.Sprintf("Save log failed: %v", msg.Err)
		} else {
			m.message = fmt.Sprintf("✓ Saved %d records to %s", msg.Count, filepath.Base(msg.Path))
		}
		return m, nil

	// ── Source error ─────────────────────────────────────────────────────────
	case ErrorMsg:
		if !m.manualDisconnect {
			m.message = msg.Err.Error()
		}
		if m.connState == ConnConnected {
			// A fatal read error occurred on active connection (e.g. cable unplugged)
			m.connState = ConnDisconnected
			m.connDetail = msg.Err.Error()
			if m.source != nil {
				m.source.Stop()
				m.source = nil
			}
			m.syncSharedState()
			if !m.manualDisconnect && m.serialCfg.Port != "" && !m.isFileSource && !m.isProcessSource && !m.isPipeSource {
				m.reconnecting = true
				m.message = "Device disconnected — auto-reconnecting…"
				return m, scheduleReconnectTick()
			}
			if m.isProcessSource {
				m.message = fmt.Sprintf("Process error: %v — press 'r' to restart", msg.Err)
			}
			return m, nil
		}
		if m.source != nil {
			return m, listenToSourceErrors(m.source)
		}
		return m, nil

	// ── Connection state ─────────────────────────────────────────────────────
	case ConnStateMsg:
		if !m.manualDisconnect {
			m.connState = msg.State
			m.connDetail = msg.Detail
		}
		if msg.State == ConnDisconnected {
			if m.source != nil {
				m.source.Stop()
				m.source = nil
			}
			m.syncSharedState()
			if !m.manualDisconnect && m.serialCfg.Port != "" && !m.isFileSource && !m.isProcessSource && !m.isPipeSource {
				if !m.reconnecting {
					m.reconnecting = true
					m.message = "Device disconnected — auto-reconnecting…"
					return m, scheduleReconnectTick()
				}
			}
			if m.isProcessSource {
				m.message = "Process stopped — press 'r' to restart"
			} else if m.isPipeSource {
				m.message = "Standard input stream ended"
			}
		} else {
			m.syncSharedState()
		}
		return m, nil

	// ── Auto-reconnect polling ───────────────────────────────────────────────
	case reconnectTickMsg:
		if m.manualDisconnect || m.connState == ConnConnected || m.serialCfg.Port == "" || m.isFileSource || m.isProcessSource || m.isPipeSource {
			m.reconnecting = false
			return m, nil
		}
		m.reconnecting = true
		return m, tryReconnectCmd(m.serialCfg)

	case reconnectFailedMsg:
		if m.manualDisconnect {
			m.reconnecting = false
			return m, nil
		}
		if msg.reason != "" {
			m.message = msg.reason
		}
		if m.connState != ConnConnected && m.serialCfg.Port != "" && !m.isFileSource && !m.isProcessSource && !m.isPipeSource {
			m.reconnecting = true
			return m, scheduleReconnectTick()
		}
		m.reconnecting = false
		return m, nil

	// ── New source connected ─────────────────────────────────────────────────
	case sourceReadyMsg:
		if m.source != nil && m.source != msg.source {
			m.source.Stop()
		}
		m.source = msg.source
		if ps, ok := msg.source.(*serial.ProcessSource); ok {
			m.isProcessSource = true
			m.processCmd = ps.Command()
			m.message = fmt.Sprintf("Running %s", ps.Command())
		} else if _, ok := msg.source.(*serial.PipeSource); ok {
			m.isPipeSource = true
			m.message = "Streaming standard input"
		} else {
			m.serialCfg.Port = msg.port
			m.message = fmt.Sprintf("Connected to %s", msg.port)
			m.saveSettings()
		}
		m.connState = ConnConnected
		m.connDetail = ""
		m.reconnecting = false
		m.manualDisconnect = false
		m.mode = modeNormal
		m.syncSharedState()
		return m, tea.Batch(listenToSource(m.source), listenToSourceErrors(m.source))

	// ── Mini-game physics tick ───────────────────────────────────────────────
	case game.TickMsg:
		if m.mode == modeGame && m.activeGame != nil {
			var cmd tea.Cmd
			m.activeGame, cmd = m.activeGame.Update(msg)
			return m, cmd
		}
		return m, nil

	// ── Mouse events ─────────────────────────────────────────────────────────
	case tea.MouseMsg:
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			if msg.Shift {
				if m.mode != modeNormal && m.mode != modeSearch && m.mode != modeFilter && m.mode != modeTimeJump {
					return m, nil
				}
				if m.scrollX > 0 {
					m.scrollX -= mouseWheelHorizontalStep
					m.clampScrollX()
				}
				if m.splitMode != SplitNone {
					m.syncActiveTabToModel()
				}
				return m, nil
			}
			switch m.mode {
			case modePortPicker:
				if m.portCursor > 0 {
					m.portCursor--
				}
			case modeProfilePicker:
				if m.profileCursor > 0 {
					m.profileCursor--
				}
			case modeFilterPresets:
				if m.presetCursor > 0 {
					m.presetCursor--
				}
			case modeRowDetail:
				if m.detailScrollOffset > 0 {
					m.detailScrollOffset -= detailModalScrollStep
					if m.detailScrollOffset < 0 {
						m.detailScrollOffset = 0
					}
				}
			case modeTXInput:
				if len(m.txSuggestions) > 0 {
					m.txSuggestionIdx--
					if m.txSuggestionIdx < 0 {
						m.txSuggestionIdx = len(m.txSuggestions) - 1
					}
					m.clampTXSuggestionOffset()
				}
			case modeHelp, modeGame, modeSavePresetPrompt, modeMarkerPrompt:
				// ignore scrolling while modal or game is active
			default:
				m.follow = false
				m.scrollOffset -= mouseWheelScrollStep
				m.clampScroll()
				if m.splitMode != SplitNone && m.syncScroll {
					m.syncOtherPaneChronologically()
				}
			}
			return m, nil

		case tea.MouseButtonWheelDown:
			if msg.Shift {
				if m.mode != modeNormal && m.mode != modeSearch && m.mode != modeFilter && m.mode != modeTimeJump {
					return m, nil
				}
				m.scrollX += mouseWheelHorizontalStep
				m.clampScrollX()
				if m.splitMode != SplitNone {
					m.syncActiveTabToModel()
				}
				return m, nil
			}
			switch m.mode {
			case modePortPicker:
				if m.portCursor < len(m.portList)-1 {
					m.portCursor++
				}
			case modeProfilePicker:
				if m.profileCursor < len(m.profileList)-1 {
					m.profileCursor++
				}
			case modeFilterPresets:
				if m.filtersCfg != nil && m.presetCursor < len(m.filtersCfg.Presets)-1 {
					m.presetCursor++
				}
			case modeRowDetail:
				m.detailScrollOffset += detailModalScrollStep
			case modeTXInput:
				if len(m.txSuggestions) > 0 {
					m.txSuggestionIdx++
					if m.txSuggestionIdx >= len(m.txSuggestions) {
						m.txSuggestionIdx = 0
					}
					m.clampTXSuggestionOffset()
				}
			case modeHelp, modeGame, modeSavePresetPrompt, modeMarkerPrompt:
				// ignore scrolling while modal or game is active
			default:
				m.scrollOffset += mouseWheelScrollStep
				m.clampScroll()
				h := m.activeDataHeight()
				if m.selectedRow >= 0 {
					m.follow = false
				} else if m.scrollOffset >= len(m.visible)-h {
					m.follow = true
				} else {
					m.follow = false
				}
				if m.splitMode != SplitNone && m.syncScroll {
					m.syncOtherPaneChronologically()
				}
			}
			return m, nil

		case tea.MouseButtonWheelLeft:
			if m.mode != modeNormal && m.mode != modeSearch && m.mode != modeFilter && m.mode != modeTimeJump {
				return m, nil
			}
			if m.scrollX > 0 {
				m.scrollX -= 6
				m.clampScrollX()
			}
			if m.splitMode != SplitNone {
				m.syncActiveTabToModel()
			}
			return m, nil

		case tea.MouseButtonWheelRight:
			if m.mode != modeNormal && m.mode != modeSearch && m.mode != modeFilter && m.mode != modeTimeJump {
				return m, nil
			}
			m.scrollX += 6
			m.clampScrollX()
			if m.splitMode != SplitNone {
				m.syncActiveTabToModel()
			}
			return m, nil
			
		default:
			switch msg.Action {
			case tea.MouseActionPress:
				if msg.Button == tea.MouseButtonLeft {
					return m.handleMousePress(msg)
				}
			case tea.MouseActionMotion:
				return m.handleMouseMotion(msg)
			case tea.MouseActionRelease:
				return m.handleMouseRelease(msg)
			}
		}

	// ── Key events ───────────────────────────────────────────────────────────
	case tea.KeyMsg:
		s := msg.String()
		if msg.Type == tea.KeyRunes {
			s = string(msg.Runes)
		}
		if isMouseSequence(s) {
			if strings.Contains(s, "64") {
				if m.mode == modeTXInput && len(m.txSuggestions) > 0 {
					m.txSuggestionIdx--
					if m.txSuggestionIdx < 0 {
						m.txSuggestionIdx = len(m.txSuggestions) - 1
					}
					m.clampTXSuggestionOffset()
					return m, nil
				}
				m.follow = false
				m.scrollOffset -= mouseWheelScrollStep
				m.clampScroll()
				if m.splitMode != SplitNone && m.syncScroll {
					m.syncOtherPaneChronologically()
				}
			} else if strings.Contains(s, "65") {
				if m.mode == modeTXInput && len(m.txSuggestions) > 0 {
					m.txSuggestionIdx++
					if m.txSuggestionIdx >= len(m.txSuggestions) {
						m.txSuggestionIdx = 0
					}
					m.clampTXSuggestionOffset()
					return m, nil
				}
				m.scrollOffset += mouseWheelScrollStep
				m.clampScroll()
				h := m.activeDataHeight()
				if m.selectedRow >= 0 {
					m.follow = false
				} else if m.scrollOffset >= len(m.visible)-h {
					m.follow = true
				} else {
					m.follow = false
				}
				if m.splitMode != SplitNone && m.syncScroll {
					m.syncOtherPaneChronologically()
				}
			}
			return m, nil
		}
		return m.handleKey(msg)
	}

	// ── FilePicker background messages (e.g. readDirMsg) ────────────────────
	if m.mode == modeFilePicker {
		var cmd tea.Cmd
		m.filePicker, cmd = m.filePicker.Update(msg)
		return m, cmd
	}

	return m, nil
}

var timestampLayouts = []string{
	"15:04:05.000000000",
	"15:04:05.000000",
	"15:04:05.000",
	"15:04:05",
	"01-02 15:04:05.000000000",
	"01-02 15:04:05.000000",
	"01-02 15:04:05.000",
	"01-02 15:04:05",
	"01/02 15:04:05.000000",
	"01/02 15:04:05.000",
	"01/02 15:04:05",
	"2006-01-02 15:04:05.000000000",
	"2006-01-02 15:04:05.000000",
	"2006-01-02 15:04:05.000",
	"2006-01-02 15:04:05",
	"2006/01/02 15:04:05.000000",
	"2006/01/02 15:04:05.000",
	"2006/01/02 15:04:05",
	"2006-01-02T15:04:05.000000000",
	"2006-01-02T15:04:05.000000",
	"2006-01-02T15:04:05.000",
	"2006-01-02T15:04:05",
	time.RFC3339Nano,
	time.RFC3339,
}

func parseTimeString(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	// Try parsing as float seconds (e.g. UNIX epoch timestamp "1694646514.123")
	// Note: We only treat float values as wall-clock timestamps if they are >= 1,000,000,000 (after Sep 2001).
	// Smaller values are monotonic device uptimes (like "5.182" or "356.432") and should not be parsed as clock dates.
	if sec, err := strconv.ParseFloat(s, 64); err == nil && sec >= 1000000000 {
		return time.Unix(0, int64(sec*float64(time.Second)))
	}

	// Normalize comma-separated milliseconds/microseconds (e.g. "00:00:03.165,977" -> "00:00:03.165977")
	normalized := strings.ReplaceAll(s, ",", ".")
	for strings.Contains(normalized, "  ") {
		normalized = strings.ReplaceAll(normalized, "  ", " ")
	}

	for _, layout := range timestampLayouts {
		if t, err := time.Parse(layout, normalized); err == nil {
			return t
		}
	}
	return time.Time{}
}

func parseLineWithTimestampFallback(p parser.Parser, line string) (record.Record, time.Time) {
	if p == nil {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			if idx := strings.Index(trimmed, "]"); idx > 1 {
				tsCandidate := trimmed[1:idx]
				if parsedTs := parseTimeString(tsCandidate); !parsedTs.IsZero() {
					return record.NewRecord(line), parsedTs
				}
			}
		}
		return record.NewRecord(line), time.Time{}
	}
	r, err := p.Parse(line)
	if err == nil {
		return r, time.Time{}
	}

	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "[") {
		if idx := strings.Index(trimmed, "]"); idx > 1 {
			tsCandidate := trimmed[1:idx]
			if parsedTs := parseTimeString(tsCandidate); !parsedTs.IsZero() {
				subLine := strings.TrimSpace(trimmed[idx+1:])
				if subLine != "" {
					if subRec, subErr := p.Parse(subLine); subErr == nil {
						subRec.Raw = line
						return subRec, parsedTs
					}
					r.Raw = line
					return r, parsedTs
				}
			}
		}
	}

	return r, time.Time{}
}

func tryParseRecordTimestamp(r record.Record, configuredField string) time.Time {
	candidates := []string{configuredField, "time", "timestamp", "ts", "_ts"}
	for _, k := range candidates {
		if k == "" {
			continue
		}
		if v, ok := r.Fields[k]; ok && v != "" {
			if t := parseTimeString(v); !t.IsZero() {
				return t
			}
		}
	}

	// Also check if r.Raw starts with a bracketed timestamp: e.g. [12:00:01.234]
	raw := strings.TrimSpace(r.Raw)
	if strings.HasPrefix(raw, "[") {
		if idx := strings.Index(raw, "]"); idx > 1 {
			if t := parseTimeString(raw[1:idx]); !t.IsZero() {
				return t
			}
		}
	}
	return time.Time{}
}

// ingestRecord processes a newly parsed or generated record, stamps arrival metadata,
// pushes it into the ring buffer, and dispatches it to all active virtual tabs.
func (m *Model) ingestRecord(r record.Record) {
	if r.Fields == nil {
		r.Fields = make(map[string]string)
	}
	ts := r.Timestamp
	if ts.IsZero() {
		ts = tryParseRecordTimestamp(r, m.tsField)
		if ts.IsZero() {
			ts = time.Now()
		}
		r.Timestamp = ts
	}
	nowStr := ts.Format(m.tsFormat)
	if !m.lastRecordTime.IsZero() {
		sub := ts.Sub(m.lastRecordTime)
		if sub < 0 && sub > -24*time.Hour && m.lastRecordTime.Year() == 0 {
			sub += 24 * time.Hour
		}
		r.Delta = sub
		r.Fields["_delta"] = timing.FormatDelta(r.Delta)
	} else {
		r.Fields["_delta"] = "---"
	}
	m.lastRecordTime = ts
	if m.deltaTracker != nil && r.Delta > 0 {
		// Classify against the EMA before updating it so sudden stalls are
		// judged against the prior cadence and frozen on the record forever.
		r.DeltaLevel = uint8(m.deltaTracker.Classify(r.Delta))
		r.HasDeltaLevel = true
		m.deltaTracker.Update(r.Delta)
	}

	if r.Fields[m.tsField] == "" {
		r.Fields[m.tsField] = nowStr
	}
	if r.Fields["_ts"] == "" {
		if r.Fields[m.tsField] != "" {
			r.Fields["_ts"] = r.Fields[m.tsField]
		} else {
			r.Fields["_ts"] = nowStr
		}
	}

	if m.decoders != nil {
		r = m.decoders.Decode(r)
	}

	m.nextRecordID++
	r.ID = m.nextRecordID
	if r.IsMarker {
		if m.bookmarks == nil {
			m.bookmarks = make(map[uint64]struct{})
		}
		m.bookmarks[r.ID] = struct{}{}
	}
	m.buffer.Add(r)
	if m.mode == modeGame {
		m.logsDuringGame++
	}

	if m.diskLogger != nil && m.diskLogger.IsActive() {
		raw := r.Raw
		if raw == "" && r.Fields != nil {
			raw = r.Fields["message"]
		}
		if raw != "" {
			line := raw
			if !r.Timestamp.IsZero() {
				const saveTimestampFmt = "2006-01-02T15:04:05.000"
				line = "[" + r.Timestamp.Format(saveTimestampFmt) + "] " + raw
			}
			m.diskLogger.WriteLine(line)

			if decoded, ok := r.DecodedMessage(); ok {
				decodedLine := "  ↳ " + decoded
				if !r.Timestamp.IsZero() {
					const saveTimestampFmt = "2006-01-02T15:04:05.000"
					decodedLine = "[" + r.Timestamp.Format(saveTimestampFmt) + "] " + decodedLine
				}
				m.diskLogger.WriteLine(decodedLine)
			}
		}
	}

	// Synchronize active interactive state from model into current tab before ingesting
	if len(m.tabs) == 0 {
		_ = m.currentTab()
	}
	curTab := m.currentTab()
	curTab.SelectedRow = m.selectedRow
	curTab.ScrollOffset = m.scrollOffset
	curTab.ScrollX = m.scrollX
	curTab.CursorCol = m.cursorCol
	curTab.CharSelStart = m.charSelStart
	curTab.CharSelEnd = m.charSelEnd

	if m.selectedRow >= len(curTab.Visible) {
		m.selectedRow = -1
	}
	if m.selectedRow >= 0 {
		m.follow = false
		curTab.Follow = false
	} else {
		curTab.Follow = m.follow
	}
	curTab.SelectedRow = m.selectedRow

	// Dispatch to all tabs
	for i := range m.tabs {
		if m.tabs[i].SelectedRow >= len(m.tabs[i].Visible) {
			m.tabs[i].SelectedRow = -1
		}
		if m.tabs[i].SelectedRow >= 0 {
			m.tabs[i].Follow = false
		}

		appended := false
		if m.tabs[i].BookmarkedOnly {
			if r.IsMarker {
				m.tabs[i].Visible = append(m.tabs[i].Visible, r)
				appended = true
			}
		} else if r.IsMarker || m.tabs[i].Filter == nil || m.tabs[i].Filter.Empty() || m.tabs[i].Filter.Matches(r) {
			m.tabs[i].Visible = append(m.tabs[i].Visible, r)
			appended = true
		}

		if appended {
			if m.buffer != nil {
				if maxCap := m.buffer.Cap(); maxCap > 0 && len(m.tabs[i].Visible) > maxCap {
					excess := len(m.tabs[i].Visible) - maxCap
					m.tabs[i].Visible = m.tabs[i].Visible[excess:]
					if m.tabs[i].SelectedRow >= 0 {
						m.tabs[i].SelectedRow -= excess
						if m.tabs[i].SelectedRow < 0 {
							m.tabs[i].SelectedRow = -1
						}
					}
					if m.tabs[i].ScrollOffset > 0 {
						m.tabs[i].ScrollOffset -= excess
						if m.tabs[i].ScrollOffset < 0 {
							m.tabs[i].ScrollOffset = 0
						}
					}
					if i == m.activeTab {
						if m.selectionStart >= 0 {
							m.selectionStart -= excess
						}
						if m.selectionEnd >= 0 {
							m.selectionEnd -= excess
						}
						if m.selectionStart < 0 && m.selectionEnd < 0 {
							m.selectionStart = -1
							m.selectionEnd = -1
						} else {
							if m.selectionStart < 0 {
								m.selectionStart = 0
							}
							if m.selectionEnd < 0 {
								m.selectionEnd = 0
							}
						}
					}
				}
			}

			if m.tabs[i].Follow && !m.paused {
				h := m.tableHeight
				if m.splitMode == SplitHorizontal {
					if i == m.paneTabIdx(0) {
						h = m.paneDataHeight(0)
					} else if i == m.paneTabIdx(1) {
						h = m.paneDataHeight(1)
					}
				}
				if len(m.tabs[i].Visible) > h {
					m.tabs[i].ScrollOffset = len(m.tabs[i].Visible) - h
				} else {
					m.tabs[i].ScrollOffset = 0
				}
			}
		}
	}

	cur := m.currentTab()
	m.visible = cur.Visible
	m.scrollOffset = cur.ScrollOffset
	m.follow = cur.Follow
	m.selectedRow = cur.SelectedRow
}

// recordTXMessage adds an outbound transmission record to the log buffer for chronological correlation.
func (m *Model) recordTXMessage(cmdText string) {
	endingStr := m.txEnding.String()
	raw := fmt.Sprintf("TX [%s] › %s", endingStr, cmdText)
	if cmdText == "" {
		raw = fmt.Sprintf("TX [%s] ›", endingStr)
	}
	r := record.NewRecord(raw)
	r.Fields["message"] = raw
	r.Fields["level"] = "TX"
	r.Fields["ending"] = endingStr
	r.Fields["raw"] = raw
	r.Fields["cmd"] = cmdText
	m.ingestRecord(r)
}

// recordTXContinuation adds an indented decoded representation under the transmitted wire command.
func (m *Model) recordTXContinuation(cmdText string) {
	raw := fmt.Sprintf("  %s", cmdText)
	r := record.NewRecord(raw)
	r.Fields["message"] = raw
	r.Fields["level"] = "TX"
	r.Fields["raw"] = raw
	r.Fields["cmd"] = cmdText
	m.ingestRecord(r)
}

// processIncomingLine handles a single raw line or prompt snapshot from the active source.
func (m *Model) processIncomingLine(rawStr string) {
	if snap, snapCol, isSnap := serial.SplitPromptSnapshotWithCol(rawStr); isSnap {
		// Non-committing idle-prompt snapshot: shell state for the input bar, never a log row.
		if prompt, remainder, ok := serial.ExtractPromptRemainder(snap); ok {
			if prompt != "" {
				m.shellPrompt = prompt + " "
			}
			// The device row is the source of truth for the input bar: it keeps the
			// local mirror and cursor position aligned across Tab, MCU history (Up/Down),
			// Left/Right/Home/End cursor edits, and prompt redraws after async logs.
			rem := serial.CleanTerminalLine(remainder)
			m.shellDeviceRow = rem
			if m.mode == modeShellInteractive {
				if rem == "" {
					m.shellSyncHold = false
				}
				if !m.shellSyncHold {
					if snapCol >= 0 {
						remRunes := utf8.RuneCountInString(rem)
						prefixRunes := utf8.RuneCountInString(snap) - remRunes
						targetCursor := snapCol - prefixRunes
						if targetCursor < 0 {
							targetCursor = 0
						} else if targetCursor > remRunes {
							targetCursor = remRunes
						}
						if m.shellInput.Value != rem || m.shellInput.Cursor != targetCursor {
							m.shellInput.SetTextAndCursor(rem, targetCursor)
						}
					} else if m.shellInput.Value != rem {
						m.shellInput.SetText(rem)
					}
				}
			}
		}
		return
	}
	if prompt, _, ok := serial.ExtractPromptRemainder(rawStr); ok && prompt != "" {
		m.shellPrompt = prompt + " "
	}

	line := serial.CleanTerminalLine(rawStr)
	if m.lineStripRe != nil {
		line = m.lineStripRe.ReplaceAllLiteralString(line, "")
		line = strings.TrimRight(line, "\r\n")
	}

	if m.lastTXCommand != "" {
		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == m.lastTXCommand {
			m.lastTXCommand = ""
			return
		}
		m.lastTXCommand = ""
	}

	// Keystroke echoes never reach this point as separate rows: the serial line
	// discipline keeps them on the pending (uncommitted) prompt row, so no
	// length-based filtering is needed and short legitimate lines ("OK") survive.
	if strings.TrimSpace(line) == "" {
		return
	}

	r, parsedTs := parseLineWithTimestampFallback(m.parser, line)
	if !parsedTs.IsZero() && r.Timestamp.IsZero() {
		r.Timestamp = parsedTs
	}
	m.ingestRecord(r)
}
