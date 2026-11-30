package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/config"
	"github.com/brenoniehues/oh-my-logs/internal/serial"
	tea "github.com/charmbracelet/bubbletea"
)

func TestParsePollDuration(t *testing.T) {
	cases := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"", defaultPollInterval, false},
		{"5s", 5 * time.Second, false},
		{"500ms", 500 * time.Millisecond, false},
		{"2m", 2 * time.Minute, false},
		{"10", 10 * time.Second, false},
		{"10ms", 0, true}, // below minPollInterval
		{"bogus", 0, true},
	}
	for _, tc := range cases {
		got, err := parsePollDuration(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("parsePollDuration(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if !tc.wantErr && got != tc.want {
			t.Errorf("parsePollDuration(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestPollModal_AddEditToggleDeleteAndStartStop(t *testing.T) {
	m := newTestModel()
	mock := newTXMockSource()
	m.source = mock
	m.connState = ConnConnected
	m.txEnding = serial.EndingCRLF
	m.width = 120
	m.height = 40

	// Open Auto-Poll modal with Shift+T
	u, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("T")})
	m = u.(Model)
	if m.mode != modePollModal {
		t.Fatalf("expected modePollModal, got %v", m.mode)
	}

	// Press 'a' to add a command: "status" every "2s"
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	m = u.(Model)
	for _, r := range "status" {
		u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m = u.(Model)
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // advance to interval
	m = u.(Model)
	m.pollIntInput.SetText("2s")
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // save job
	m = u.(Model)

	if len(m.pollJobs) != 1 || m.pollJobs[0].Command != "status" || m.pollJobs[0].IntervalMs != 2000 || !m.pollJobs[0].Enabled {
		t.Fatalf("unexpected pollJobs after add: %+v", m.pollJobs)
	}

	// Step interval right (2s -> 5s)
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = u.(Model)
	if m.pollJobs[0].IntervalMs != 5000 {
		t.Fatalf("expected interval 5000ms after right arrow, got %d", m.pollJobs[0].IntervalMs)
	}

	// Start scheduler with 's' -> immediately sends first TX and schedules ticks
	u, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = u.(Model)
	if !m.pollRunning || m.pollSentCount != 1 {
		t.Fatalf("expected pollRunning=true and sentCount=1, got running=%v sent=%d", m.pollRunning, m.pollSentCount)
	}
	if cmd == nil {
		t.Fatal("expected non-nil batch cmd on poll start")
	}

	// Verify status bar displays active POLL badge and modal renders cleanly
	status := m.viewStatusBar()
	if !strings.Contains(status, "POLL") {
		t.Errorf("expected POLL badge in status bar, got %q", status)
	}
	modalView := m.viewPollModal()
	if !strings.Contains(modalView, "status") || !strings.Contains(modalView, "RUNNING") {
		t.Errorf("expected command & RUNNING in modal view, got:\n%s", modalView)
	}

	// Simulate a matching pollTickMsg -> sends again
	gen := m.pollGen
	u, _ = m.Update(pollTickMsg{gen: gen, jobIdx: 0})
	m = u.(Model)
	if m.pollSentCount != 2 {
		t.Fatalf("expected sentCount=2 after tick, got %d", m.pollSentCount)
	}

	// Disconnect pauses sending without stopping scheduler
	m.connState = ConnDisconnected
	u, _ = m.Update(pollTickMsg{gen: gen, jobIdx: 0})
	m = u.(Model)
	if m.pollSentCount != 2 || !m.pollRunning {
		t.Fatalf("expected disconnect to skip send while staying running: sent=%d running=%v", m.pollSentCount, m.pollRunning)
	}

	// Reconnect resumes sending on next tick
	m.connState = ConnConnected
	u, _ = m.Update(pollTickMsg{gen: gen, jobIdx: 0})
	m = u.(Model)
	if m.pollSentCount != 3 {
		t.Fatalf("expected send to resume after reconnect, sent=%d", m.pollSentCount)
	}

	// Stop scheduler -> stale ticks with old gen must be ignored
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("s")})
	m = u.(Model)
	if m.pollRunning {
		t.Fatal("expected pollRunning=false after stop")
	}
	u, _ = m.Update(pollTickMsg{gen: gen, jobIdx: 0})
	m = u.(Model)
	if m.pollSentCount != 3 {
		t.Fatalf("stale tick after stop should be ignored, sent=%d", m.pollSentCount)
	}

	// Toggle off with Space, then delete with 'd'
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeySpace})
	m = u.(Model)
	if m.pollJobs[0].Enabled {
		t.Fatal("expected job to be disabled after Space")
	}
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	m = u.(Model)
	if len(m.pollJobs) != 0 {
		t.Fatalf("expected empty pollJobs after delete, got %+v", m.pollJobs)
	}

	// Esc closes modal back to normal
	u, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = u.(Model)
	if m.mode != modeNormal {
		t.Fatalf("expected modeNormal after Esc, got %v", m.mode)
	}
}

func TestPollModal_SettingsPersistence(t *testing.T) {
	tmpDir := t.TempDir()
	appCfg := &config.AppConfig{ConfigDir: tmpDir}

	m := newTestModel()
	m.appConfig = appCfg
	m.pollJobs = []config.PollJob{
		{Command: "kernel uptime", IntervalMs: 10000, Enabled: true},
		{Command: "status", IntervalMs: 5000, Enabled: false},
	}
	m.pollLogTX = false
	m.saveSettings()

	loaded, err := appCfg.LoadSettings()
	if err != nil {
		t.Fatalf("LoadSettings: %v", err)
	}
	m2 := newTestModel()
	m2.initPollFromSettings(loaded)
	if len(m2.pollJobs) != 2 || m2.pollJobs[0].Command != "kernel uptime" || m2.pollJobs[1].Enabled {
		t.Fatalf("persisted pollJobs mismatch: %+v", m2.pollJobs)
	}
	if m2.pollLogTX {
		t.Fatalf("expected pollLogTX=false after reload")
	}

	m2.width = 120
	m2.height = 40
	if help := m2.viewHelpModal(); !strings.Contains(help, "Auto-poll TX scheduler") {
		t.Errorf("expected Help modal to document Shift+T Auto-poll TX shortcut")
	}
}
