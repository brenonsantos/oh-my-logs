package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/config"
	"github.com/brenoniehues/oh-my-logs/internal/serial"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// pollTickMsg fires when a scheduled Auto-Poll TX job is due to transmit.
// gen guards against stale ticks after stopping or reconfiguring the scheduler.
type pollTickMsg struct {
	gen    int
	jobIdx int
}

type pollModalEditStage int

const (
	pollEditNone pollModalEditStage = iota
	pollEditCommand
	pollEditInterval
)

var pollIntervalPresets = []time.Duration{
	250 * time.Millisecond,
	500 * time.Millisecond,
	1 * time.Second,
	2 * time.Second,
	5 * time.Second,
	10 * time.Second,
	30 * time.Second,
	1 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
}

const (
	defaultPollInterval = 5 * time.Second
	minPollInterval     = 50 * time.Millisecond
)

func (m *Model) initPollFromSettings(s *config.Settings) {
	m.pollLogTX = true
	m.pollCmdInput = NewTextInput(false)
	m.pollIntInput = NewTextInput(false)
	if s == nil {
		return
	}
	if s.PollLogTX != nil {
		m.pollLogTX = *s.PollLogTX
	}
	if len(s.PollJobs) > 0 {
		m.pollJobs = make([]config.PollJob, len(s.PollJobs))
		copy(m.pollJobs, s.PollJobs)
		for i := range m.pollJobs {
			if m.pollJobs[i].IntervalMs < int(minPollInterval.Milliseconds()) {
				m.pollJobs[i].IntervalMs = int(defaultPollInterval.Milliseconds())
			}
		}
	}
}

func pollJobDuration(j config.PollJob) time.Duration {
	if j.IntervalMs < int(minPollInterval.Milliseconds()) {
		return defaultPollInterval
	}
	return time.Duration(j.IntervalMs) * time.Millisecond
}

func formatPollDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	if d >= time.Minute && d%time.Second == 0 {
		m := int(d / time.Minute)
		s := int((d % time.Minute) / time.Second)
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	if d%time.Second == 0 {
		return fmt.Sprintf("%ds", int(d/time.Second))
	}
	return d.String()
}

func parsePollDuration(raw string) (time.Duration, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return defaultPollInterval, nil
	}
	// Allow bare numbers as seconds (e.g. "5" -> 5s).
	if d, err := time.ParseDuration(s); err == nil {
		if d < minPollInterval {
			return 0, fmt.Errorf("interval must be >= %v", minPollInterval)
		}
		return d, nil
	}
	if d, err := time.ParseDuration(s + "s"); err == nil {
		if d < minPollInterval {
			return 0, fmt.Errorf("interval must be >= %v", minPollInterval)
		}
		return d, nil
	}
	return 0, fmt.Errorf("invalid interval %q (use e.g. 500ms, 5s, 1m)", raw)
}

func stepPollInterval(cur time.Duration, delta int) time.Duration {
	if delta > 0 {
		for _, p := range pollIntervalPresets {
			if p > cur {
				return p
			}
		}
		return pollIntervalPresets[len(pollIntervalPresets)-1]
	}
	for i := len(pollIntervalPresets) - 1; i >= 0; i-- {
		if pollIntervalPresets[i] < cur {
			return pollIntervalPresets[i]
		}
	}
	return pollIntervalPresets[0]
}

func (m Model) enabledPollCount() int {
	n := 0
	for _, j := range m.pollJobs {
		if j.Enabled && strings.TrimSpace(j.Command) != "" {
			n++
		}
	}
	return n
}

func schedulePollTick(gen, jobIdx int, interval time.Duration) tea.Cmd {
	return tea.Tick(interval, func(time.Time) tea.Msg {
		return pollTickMsg{gen: gen, jobIdx: jobIdx}
	})
}

func (m *Model) startPolling() tea.Cmd {
	if m.enabledPollCount() == 0 {
		m.pollRunning = false
		m.message = "Auto-Poll: add or enable at least one command first"
		return nil
	}
	m.pollGen++
	m.pollRunning = true
	m.pollSentCount = 0
	m.pollJobSent = make([]int, len(m.pollJobs))
	gen := m.pollGen

	var cmds []tea.Cmd
	for idx, j := range m.pollJobs {
		if !j.Enabled || strings.TrimSpace(j.Command) == "" {
			continue
		}
		// Fire immediately on start, then continue on the configured interval.
		if txCmd := m.sendPollJob(idx, j); txCmd != nil {
			cmds = append(cmds, txCmd)
		}
		cmds = append(cmds, schedulePollTick(gen, idx, pollJobDuration(j)))
	}
	m.message = fmt.Sprintf("Auto-Poll started (%d active)", m.enabledPollCount())
	return tea.Batch(cmds...)
}

func (m *Model) stopPolling() {
	if !m.pollRunning {
		return
	}
	m.pollGen++
	m.pollRunning = false
	m.message = fmt.Sprintf("Auto-Poll stopped (%d sent)", m.pollSentCount)
}

// restartPollingIfActive refreshes active timers after a job list edit.
func (m *Model) restartPollingIfActive() tea.Cmd {
	if !m.pollRunning {
		return nil
	}
	if m.enabledPollCount() == 0 {
		m.stopPolling()
		return nil
	}
	if len(m.pollJobSent) < len(m.pollJobs) {
		extra := make([]int, len(m.pollJobs)-len(m.pollJobSent))
		m.pollJobSent = append(m.pollJobSent, extra...)
	}
	m.pollGen++
	gen := m.pollGen
	var cmds []tea.Cmd
	for idx, j := range m.pollJobs {
		if !j.Enabled || strings.TrimSpace(j.Command) == "" {
			continue
		}
		cmds = append(cmds, schedulePollTick(gen, idx, pollJobDuration(j)))
	}
	return tea.Batch(cmds...)
}

func (m *Model) sendPollJob(jobIdx int, job config.PollJob) tea.Cmd {
	if m.connState != ConnConnected || m.source == nil {
		return nil
	}
	payload, err := serial.FormatTXPayload(job.Command, m.txEnding)
	if err != nil {
		m.message = fmt.Sprintf("Auto-Poll TX error: %v", err)
		return nil
	}
	if len(payload) == 0 {
		return nil
	}
	m.pollSentCount++
	if jobIdx >= 0 && jobIdx < len(m.pollJobSent) {
		m.pollJobSent[jobIdx]++
	}
	if m.pollLogTX {
		m.recordTXMessage(job.Command)
	}
	return m.shellWrite(payload)
}

func (m Model) handlePollTick(msg pollTickMsg) (tea.Model, tea.Cmd) {
	if !m.pollRunning || msg.gen != m.pollGen {
		return m, nil
	}
	if msg.jobIdx < 0 || msg.jobIdx >= len(m.pollJobs) {
		return m, nil
	}
	job := m.pollJobs[msg.jobIdx]
	if !job.Enabled || strings.TrimSpace(job.Command) == "" {
		return m, nil
	}

	var cmds []tea.Cmd
	if txCmd := m.sendPollJob(msg.jobIdx, job); txCmd != nil {
		cmds = append(cmds, txCmd)
	}
	cmds = append(cmds, schedulePollTick(msg.gen, msg.jobIdx, pollJobDuration(job)))
	return m, tea.Batch(cmds...)
}

func (m Model) handlePollModalKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	// Sub-mode: inline editing command or interval.
	if m.pollEditStage != pollEditNone {
		switch {
		case keyMatches(msg, m.keys.Cancel) || msg.Type == tea.KeyEsc:
			m.pollEditStage = pollEditNone
			m.pollEditIdx = -1
			m.pollCmdInput.Reset()
			m.pollIntInput.Reset()
			return m, nil

		case keyMatches(msg, m.keys.Confirm) || msg.Type == tea.KeyEnter:
			if m.pollEditStage == pollEditCommand {
				if strings.TrimSpace(m.pollCmdInput.Value) == "" {
					m.message = "Auto-Poll: command cannot be empty"
					return m, nil
				}
				m.pollEditStage = pollEditInterval
				return m, nil
			}
			// pollEditInterval: validate & save job
			dur, err := parsePollDuration(m.pollIntInput.Value)
			if err != nil {
				m.message = err.Error()
				return m, nil
			}
			cmdText := strings.TrimSpace(m.pollCmdInput.Value)
			if m.pollEditIdx >= 0 && m.pollEditIdx < len(m.pollJobs) {
				m.pollJobs[m.pollEditIdx].Command = cmdText
				m.pollJobs[m.pollEditIdx].IntervalMs = int(dur.Milliseconds())
			} else {
				m.pollJobs = append(m.pollJobs, config.PollJob{
					Command:    cmdText,
					IntervalMs: int(dur.Milliseconds()),
					Enabled:    true,
				})
				m.pollCursor = len(m.pollJobs) - 1
			}
			m.pollEditStage = pollEditNone
			m.pollEditIdx = -1
			m.pollCmdInput.Reset()
			m.pollIntInput.Reset()
			m.saveSettings()
			return m, m.restartPollingIfActive()

		default:
			if m.pollEditStage == pollEditCommand {
				m.pollCmdInput.HandleKey(msg)
			} else {
				m.pollIntInput.HandleKey(msg)
			}
			return m, nil
		}
	}

	// List / control mode inside Auto-Poll modal.
	switch {
	case keyMatches(msg, m.keys.Cancel) || msg.Type == tea.KeyEsc:
		m.mode = modeNormal
		return m, nil

	case keyMatches(msg, m.keys.ScrollUp):
		if m.pollCursor > 0 {
			m.pollCursor--
		}
		return m, nil

	case keyMatches(msg, m.keys.ScrollDown):
		if m.pollCursor < len(m.pollJobs)-1 {
			m.pollCursor++
		}
		return m, nil

	case msg.String() == "a":
		m.pollEditStage = pollEditCommand
		m.pollEditIdx = -1
		m.pollCmdInput.Reset()
		m.pollIntInput.SetText("5s")
		return m, nil

	case msg.String() == "e":
		if m.pollCursor >= 0 && m.pollCursor < len(m.pollJobs) {
			j := m.pollJobs[m.pollCursor]
			m.pollEditStage = pollEditCommand
			m.pollEditIdx = m.pollCursor
			m.pollCmdInput.SetText(j.Command)
			m.pollIntInput.SetText(formatPollDuration(pollJobDuration(j)))
		}
		return m, nil

	case msg.String() == "d" || msg.Type == tea.KeyDelete || msg.Type == tea.KeyBackspace:
		if m.pollCursor >= 0 && m.pollCursor < len(m.pollJobs) {
			m.pollJobs = append(m.pollJobs[:m.pollCursor], m.pollJobs[m.pollCursor+1:]...)
			if m.pollCursor < len(m.pollJobSent) {
				m.pollJobSent = append(m.pollJobSent[:m.pollCursor], m.pollJobSent[m.pollCursor+1:]...)
			}
			if m.pollCursor >= len(m.pollJobs) && m.pollCursor > 0 {
				m.pollCursor--
			}
			m.saveSettings()
			return m, m.restartPollingIfActive()
		}
		return m, nil

	case msg.String() == " " || msg.Type == tea.KeySpace:
		if m.pollCursor >= 0 && m.pollCursor < len(m.pollJobs) {
			m.pollJobs[m.pollCursor].Enabled = !m.pollJobs[m.pollCursor].Enabled
			m.saveSettings()
			return m, m.restartPollingIfActive()
		}
		return m, nil

	case msg.String() == "left" || msg.String() == "h" || msg.String() == "-":
		if m.pollCursor >= 0 && m.pollCursor < len(m.pollJobs) {
			next := stepPollInterval(pollJobDuration(m.pollJobs[m.pollCursor]), -1)
			m.pollJobs[m.pollCursor].IntervalMs = int(next.Milliseconds())
			m.saveSettings()
			return m, m.restartPollingIfActive()
		}
		return m, nil

	case msg.String() == "right" || msg.String() == "l" || msg.String() == "+" || msg.String() == "=":
		if m.pollCursor >= 0 && m.pollCursor < len(m.pollJobs) {
			next := stepPollInterval(pollJobDuration(m.pollJobs[m.pollCursor]), 1)
			m.pollJobs[m.pollCursor].IntervalMs = int(next.Milliseconds())
			m.saveSettings()
			return m, m.restartPollingIfActive()
		}
		return m, nil

	case msg.String() == "t":
		m.pollLogTX = !m.pollLogTX
		m.saveSettings()
		return m, nil

	case msg.String() == "s" || keyMatches(msg, m.keys.Confirm) || msg.Type == tea.KeyEnter:
		if m.pollRunning {
			m.stopPolling()
			return m, nil
		}
		return m, m.startPolling()
	}

	return m, nil
}

func (m Model) viewPollModal() string {
	modalWidth := 80
	maxModalW := m.width - 6
	if maxModalW < 40 {
		maxModalW = m.width
	}
	if modalWidth > maxModalW {
		modalWidth = maxModalW
	}
	innerW := modalWidth - 6
	if innerW < 30 {
		innerW = 30
	}

	divider := theme.Muted.Render(strings.Repeat("─", innerW))

	// 1. Header row: title on left, status pill right-aligned.
	titleStr := theme.ModalTitle.Render("⏱  Auto-Poll TX Scheduler")
	statusBadge := theme.Muted.Render("○ STOPPED")
	if m.pollRunning {
		if m.connState == ConnConnected {
			statusBadge = theme.TitleConnOn.Bold(true).Render(fmt.Sprintf("● RUNNING · %d sent", m.pollSentCount))
		} else {
			statusBadge = theme.Warning.Bold(true).Render("◐ WAITING FOR PORT")
		}
	}
	headerGap := innerW - lipgloss.Width(titleStr) - lipgloss.Width(statusBadge)
	if headerGap < 2 {
		headerGap = 2
	}

	var sb strings.Builder
	sb.WriteString(titleStr + strings.Repeat(" ", headerGap) + statusBadge + "\n")
	sb.WriteString(divider + "\n")

	// 2. Options / environment bar.
	logTXVal := theme.Muted.Render("OFF")
	if m.pollLogTX {
		logTXVal = theme.TitleConnOn.Render("ON")
	}
	diskVal := theme.Warning.Render("OFF")
	if m.directToDiskPath != "" {
		diskVal = theme.TitleConnOn.Render("ON")
	}
	metaLine := fmt.Sprintf("%s %s   %s %s %s   %s %s %s",
		theme.Muted.Render("Ending:"), theme.Accent.Bold(true).Render(m.txEnding.String()),
		theme.Muted.Render("│"), theme.Muted.Render("Log TX (t):"), logTXVal,
		theme.Muted.Render("│"), theme.Muted.Render("Direct-to-Disk:"), diskVal,
	)
	sb.WriteString(metaLine + "\n")
	sb.WriteString(divider + "\n")

	// 3. Command table.
	const (
		intervalColW = 14 // e.g. "◀  1m05s  ▶"
		sentColW     = 7  // right-aligned count
	)
	cmdColW := innerW - 6 - intervalColW - sentColW - 4
	if cmdColW < 12 {
		cmdColW = 12
	}

	if len(m.pollJobs) == 0 {
		sb.WriteString("\n")
		sb.WriteString("  " + theme.Muted.Render("No periodic commands configured yet.") + "\n")
		sb.WriteString("  " + theme.Muted.Render("Press ") + theme.KeyName.Render("a") + theme.Muted.Render(" to add a command (e.g. ") + theme.Accent.Render("status") + theme.Muted.Render(" every ") + theme.Accent.Render("5s") + theme.Muted.Render(").") + "\n\n")
	} else {
		// Column headers
		hdr := fmt.Sprintf("      %s  %s  %s",
			padOrTrunc("COMMAND", cmdColW),
			padOrTrunc("INTERVAL", intervalColW),
			fmt.Sprintf("%*s", sentColW, "SENT"),
		)
		sb.WriteString(theme.Muted.Render(hdr) + "\n")

		maxVisible := 7
		startIdx := 0
		if m.pollCursor >= maxVisible {
			startIdx = m.pollCursor - maxVisible + 1
		}
		endIdx := startIdx + maxVisible
		if endIdx > len(m.pollJobs) {
			endIdx = len(m.pollJobs)
		}

		for i := startIdx; i < endIdx; i++ {
			j := m.pollJobs[i]
			isSel := (i == m.pollCursor && m.pollEditStage == pollEditNone)
			sent := 0
			if i < len(m.pollJobSent) {
				sent = m.pollJobSent[i]
			}

			dot := theme.Muted.Render("○")
			if j.Enabled {
				dot = theme.TitleConnOn.Render("●")
			}

			cmdText := padOrTrunc(j.Command, cmdColW)
			durText := formatPollDuration(pollJobDuration(j))
			sentText := fmt.Sprintf("%*d", sentColW, sent)

			if isSel {
				ptr := theme.Accent.Bold(true).Render("›")
				intStr := fmt.Sprintf("◀ %-6s ▶", durText)
				intPadded := padOrTrunc(intStr, intervalColW)
				sb.WriteString(fmt.Sprintf(" %s %s  %s  %s  %s\n",
					ptr,
					dot,
					theme.ModalSelected.Render(cmdText),
					theme.Accent.Bold(true).Render(intPadded),
					theme.Content.Render(sentText),
				))
			} else {
				intPadded := padOrTrunc("  "+durText, intervalColW)
				cmdRendered := theme.ModalItem.Render(cmdText)
				intRendered := theme.Muted.Render(intPadded)
				if !j.Enabled {
					cmdRendered = theme.Muted.Render(cmdText)
				}
				sb.WriteString(fmt.Sprintf("   %s  %s  %s  %s\n",
					dot,
					cmdRendered,
					intRendered,
					theme.Muted.Render(sentText),
				))
			}
		}
		if len(m.pollJobs) > maxVisible {
			sb.WriteString(theme.Muted.Render(fmt.Sprintf("  … showing %d-%d of %d commands", startIdx+1, endIdx, len(m.pollJobs))) + "\n")
		}
	}

	sb.WriteString(divider + "\n")

	// 4. Inline editor OR primary action + key hints footer.
	if m.pollEditStage == pollEditCommand {
		stepTag := theme.Accent.Bold(true).Render("[1/2]")
		label := " Add Command: "
		if m.pollEditIdx >= 0 {
			label = " Edit Command: "
		}
		sb.WriteString(stepTag + theme.Content.Bold(true).Render(label) + m.pollCmdInput.Render(theme.Content) + "\n")
		sb.WriteString(theme.ModalFooter.Render("Enter next (interval) · supports \\x02, \\r escapes · Esc cancel"))
	} else if m.pollEditStage == pollEditInterval {
		stepTag := theme.Accent.Bold(true).Render("[2/2]")
		sb.WriteString(theme.Muted.Render("Command: ") + theme.Content.Render(m.pollCmdInput.Value) + "\n")
		sb.WriteString(stepTag + theme.Content.Bold(true).Render(" Interval: ") + m.pollIntInput.Render(theme.Content) + "  " + theme.Muted.Render("(e.g. 500ms, 5s, 1m)") + "\n")
		sb.WriteString(theme.ModalFooter.Render("Enter save · Esc cancel"))
	} else {
		var cta string
		if m.pollRunning {
			cta = theme.Warning.Bold(true).Render("■ [s / Enter] Stop Scheduler")
		} else {
			cta = theme.TitleConnOn.Bold(true).Render("▶ [s / Enter] Start Scheduler")
		}
		sb.WriteString(cta + "\n")
		hints := fmt.Sprintf("%s add · %s edit · %s toggle · %s interval · %s del · %s log TX · %s close",
			theme.KeyName.Render("a"),
			theme.KeyName.Render("e"),
			theme.KeyName.Render("Space"),
			theme.KeyName.Render("←/→"),
			theme.KeyName.Render("d"),
			theme.KeyName.Render("t"),
			theme.KeyName.Render("Esc"),
		)
		sb.WriteString(theme.Muted.Render(hints))
	}

	modalBox := theme.ModalBox.Width(modalWidth).Render(sb.String())
	return centerBox(m.width, m.tableHeight+2, modalBox)
}
