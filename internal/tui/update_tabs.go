package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/export"
	"github.com/brenoniehues/oh-my-logs/internal/record"
	tea "github.com/charmbracelet/bubbletea"
)

// rebuildVisible refilters the buffer and updates m.visible and the active tab.
func (m *Model) rebuildVisible() {
	all := m.buffer.All()
	var base []record.Record
	if m.activeFilter == nil || m.activeFilter.Empty() {
		base = all
	} else {
		base = make([]record.Record, 0, len(all))
		for _, r := range all {
			if m.activeFilter.Matches(r) {
				base = append(base, r)
			}
		}
	}

	if m.bookmarkedOnly {
		out := make([]record.Record, 0, len(base))
		for _, r := range base {
			if _, ok := m.bookmarks[r.ID]; ok {
				out = append(out, r)
			}
		}
		m.visible = out
	} else {
		m.visible = base
	}

	if len(m.tabs) > 0 {
		cur := m.currentTab()
		cur.Visible = m.visible
		cur.BookmarkedOnly = m.bookmarkedOnly
	}
}

// rebuildAllTabs refilters the buffer across all tabs (e.g. on profile reload).
func (m *Model) rebuildAllTabs() {
	all := m.buffer.All()
	for i := range m.tabs {
		t := &m.tabs[i]
		var base []record.Record
		if t.Filter == nil || t.Filter.Empty() {
			base = all
		} else {
			base = make([]record.Record, 0, len(all))
			for _, r := range all {
				if t.Filter.Matches(r) {
					base = append(base, r)
				}
			}
		}

		if t.BookmarkedOnly {
			out := make([]record.Record, 0, len(base))
			for _, r := range base {
				if _, ok := m.bookmarks[r.ID]; ok {
					out = append(out, r)
				}
			}
			t.Visible = out
		} else {
			t.Visible = base
		}
	}
	m.syncModelToActiveTab()
	m.clampScroll()
}

func (m Model) handleCreateNewTab() (tea.Model, tea.Cmd) {
	m.syncActiveTabToModel()
	newIdx := len(m.tabs)
	name := fmt.Sprintf("Tab %d", newIdx+1)
	newTab := Tab{
		Name: name,
		ViewportState: ViewportState{
			Follow:       true,
			Visible:      m.buffer.All(),
			SelectedRow:  -1,
			CursorCol:    -1,
			CharSelStart: -1,
			CharSelEnd:   -1,
		},
	}
	if len(newTab.Visible) > m.activeDataHeight() {
		newTab.ScrollOffset = len(newTab.Visible) - m.activeDataHeight()
	}
	m.tabs = append(m.tabs, newTab)
	m.activeTab = newIdx
	m.syncModelToActiveTab()
	m.recalcLayout()
	m.mode = modeFilter
	m.filterInput.Clear()
	m.message = fmt.Sprintf("Created %s — enter filter (or Enter/Esc for all)", name)
	return m, nil
}

func (m Model) handleCloseActiveTab() (tea.Model, tea.Cmd) {
	if len(m.tabs) <= 1 {
		m.message = "Cannot close the only tab"
		return m, nil
	}
	closedName := m.tabs[m.activeTab].DisplayName(m.activeTab + 1)
	m.tabs = append(m.tabs[:m.activeTab], m.tabs[m.activeTab+1:]...)
	if m.activeTab >= len(m.tabs) {
		m.activeTab = len(m.tabs) - 1
	}
	for i := range m.tabs {
		if strings.HasPrefix(m.tabs[i].Name, "Tab ") && m.tabs[i].FilterRaw == "" {
			m.tabs[i].Name = fmt.Sprintf("Tab %d", i+1)
		}
	}
	m.syncModelToActiveTab()
	m.recalcLayout()
	m.message = fmt.Sprintf("Closed %s", closedName)
	return m, nil
}

func (m *Model) scrollToMatch(idx int) {
	m.follow = false
	// Center the match in the viewport
	half := m.activeDataHeight() / 2
	m.scrollOffset = idx - half
	m.clampScroll()
}

// runSearch finds all visible rows matching the search string.
func (m *Model) runSearch() {
	m.searchMatches = nil
	q := m.searchInput.Value
	if q == "" {
		return
	}

	pattern := regexp.QuoteMeta(q)
	if m.searchWholeWord {
		pattern = `\b` + pattern + `\b`
	}
	if !m.searchCaseSensitive {
		pattern = `(?i)` + pattern
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return
	}

	for i, r := range m.visible {
		matched := false
		for _, v := range r.Fields {
			if re.MatchString(v) {
				m.searchMatches = append(m.searchMatches, i)
				matched = true
				break
			}
		}
		if !matched && r.Raw != "" {
			if re.MatchString(r.Raw) {
				m.searchMatches = append(m.searchMatches, i)
			}
		}
	}

	m.searchCursor = 0
	if len(m.searchMatches) > 0 {
		m.scrollToMatch(m.searchMatches[0])
	}
}


func (m *Model) nextSearchMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchCursor = (m.searchCursor + 1) % len(m.searchMatches)
	m.scrollToMatch(m.searchMatches[m.searchCursor])
}

func (m *Model) prevSearchMatch() {
	if len(m.searchMatches) == 0 {
		return
	}
	m.searchCursor = (m.searchCursor - 1 + len(m.searchMatches)) % len(m.searchMatches)
	m.scrollToMatch(m.searchMatches[m.searchCursor])
}

func (m *Model) scrollToBottom() {
	h := m.activeDataHeight()
	if len(m.visible) > h {
		m.scrollOffset = len(m.visible) - h
	} else {
		m.scrollOffset = 0
	}
}

func (m *Model) clampScroll() {
	if m.scrollOffset < 0 {
		m.scrollOffset = 0
	}
	h := m.activeDataHeight()
	maxOffset := len(m.visible) - h
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.scrollOffset > maxOffset {
		m.scrollOffset = maxOffset
	}
	if m.selectedRow >= len(m.visible) {
		m.selectedRow = -1
	}
	if m.selectedRow >= 0 {
		m.follow = false
	}
	if len(m.tabs) > 0 {
		cur := m.currentTab()
		cur.ScrollOffset = m.scrollOffset
		cur.Follow = m.follow
		cur.SelectedRow = m.selectedRow
		cur.CursorCol = m.cursorCol
		cur.CharSelStart = m.charSelStart
		cur.CharSelEnd = m.charSelEnd
	}
}

func (m *Model) clampScrollX() {
	if m.scrollX < 0 {
		m.scrollX = 0
	}
	containerW := m.tableWidth()
	curTab := m.currentTab()
	if m.splitMode == SplitVertical {
		splitX := (containerW - 1) / 2
		if m.activePane == 0 {
			containerW = splitX
		} else {
			containerW = containerW - splitX - 1
		}
	}
	maxW := m.maxContentWidthForTab(curTab, containerW)
	maxScroll := maxW - containerW
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scrollX > maxScroll {
		m.scrollX = maxScroll
	}
	if curTab != nil {
		curTab.ScrollX = m.scrollX
	}
}

func (m *Model) recalcLayout() {
	if m.height <= 0 {
		return
	}
	fixed := fixedChromeRows
	if len(m.tabs) > 1 {
		fixed += tabBarChromeRows
	}
	avail := m.height - fixed
	if avail < 1 {
		avail = 1
	}

	if m.isInspectorActive() && avail >= minDrawerAvailHeight {
		// Allocate drawer: ~35% of avail height (min 4 rows, max 10 rows)
		drawerH := avail * drawerHeightPercent / 100
		if drawerH < minDrawerHeight {
			drawerH = minDrawerHeight
		} else if drawerH > maxDrawerHeight {
			drawerH = maxDrawerHeight
		}
		m.inspectorHeight = drawerH
		m.tableHeight = avail - drawerH - inspectorDividerRows
		if m.tableHeight < minTableHeight {
			m.tableHeight = minTableHeight
		}
	} else {
		m.inspectorHeight = 0
		m.tableHeight = avail
	}
}

// cmdSaveLogToPath saves all records in the buffer to the specified file path.
// If path ends in .html/.htm, it writes a self-contained interactive HTML Log Capsule;
// otherwise it writes timestamp-prefixed plain text lines.
func (m *Model) cmdSaveLogToPath(path string) tea.Cmd {
	const saveTimestampFmt = "2006-01-02T15:04:05.000"
	lowerPath := strings.ToLower(path)
	isHTML := strings.HasSuffix(lowerPath, ".html") || strings.HasSuffix(lowerPath, ".htm")

	var htmlOpts export.HTMLOptions
	if isHTML {
		profName := "Raw"
		if m.profile != nil && m.profile.Name != "" {
			profName = m.profile.Name
		}
		bmCopy := make(map[uint64]bool, len(m.bookmarks))
		for id := range m.bookmarks {
			bmCopy[id] = true
		}
		htmlOpts = export.HTMLOptions{
			Title:       fmt.Sprintf("oh-my-logs — %s", filepath.Base(path)),
			ProfileName: profName,
			Port:        m.serialCfg.Port,
			Baud:        m.serialCfg.Baud,
			ExportedAt:  time.Now(),
			Bookmarks:   bmCopy,
		}
	}

	return func() tea.Msg {
		all := m.buffer.All()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return LogSavedMsg{Path: path, Err: fmt.Errorf("create directory: %w", err)}
		}
		f, err := os.Create(path)
		if err != nil {
			return LogSavedMsg{Path: path, Err: fmt.Errorf("save log: %w", err)}
		}
		defer f.Close()

		if isHTML {
			if err := export.WriteHTMLCapsule(f, all, htmlOpts); err != nil {
				return LogSavedMsg{Path: path, Err: fmt.Errorf("export html: %w", err)}
			}
			return LogSavedMsg{Path: path, Count: len(all)}
		}

		for _, r := range all {
			line := r.Raw
			if !r.Timestamp.IsZero() {
				line = "[" + r.Timestamp.Format(saveTimestampFmt) + "] " + r.Raw
			}
			if _, err := fmt.Fprintln(f, line); err != nil {
				return LogSavedMsg{Path: path, Err: fmt.Errorf("save log: %w", err)}
			}
			if decoded, ok := r.DecodedMessage(); ok {
				decodedLine := "  ↳ " + decoded
				if !r.Timestamp.IsZero() {
					decodedLine = "[" + r.Timestamp.Format(saveTimestampFmt) + "] " + decodedLine
				}
				if _, err := fmt.Fprintln(f, decodedLine); err != nil {
					return LogSavedMsg{Path: path, Err: fmt.Errorf("save log: %w", err)}
				}
			}
		}
		return LogSavedMsg{Path: path, Count: len(all)}
	}
}

// cmdSaveLog saves all raw lines in the buffer to a timestamped file in the default directory.
func (m *Model) cmdSaveLog() tea.Cmd {
	prefix := m.directToDiskPrefix
	if prefix == "" {
		prefix = "oml"
	}
	dir := ""
	if m.settings != nil && m.settings.LogDir != "" {
		dir = m.settings.LogDir
	}
	if dir == "" {
		dir = "."
	}
	path := GenerateTimestampLogPathWithPrefix(dir, prefix)
	return m.cmdSaveLogToPath(path)
}
