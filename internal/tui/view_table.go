package tui

import (
	"strings"
	"time"

	"github.com/brenoniehues/oh-my-logs/internal/record"
	"github.com/brenoniehues/oh-my-logs/internal/serial"
	"github.com/brenoniehues/oh-my-logs/internal/timing"
	"github.com/charmbracelet/lipgloss"
)

// viewTableHeader renders the column header row with horizontal window panning.
func (m Model) viewTableHeader() string {
	availW := m.tableWidth() - 3
	if availW < 0 {
		availW = 0
	}
	renderedHeaders := m.renderRow(func(col record.Column, w int) string {
		return theme.Header.Render(padOrTrunc(col.Title, w))
	})
	slicedHeaders := ansiCut(renderedHeaders, m.scrollX, availW)
	headerLine := "   " + slicedHeaders
	tw := m.tableWidth()
	if curW := lipgloss.Width(headerLine); curW < tw {
		headerLine += strings.Repeat(" ", tw-curW)
	} else if curW > tw {
		headerLine = ansiCut(headerLine, 0, tw)
	}
	return headerLine
}

// viewTable renders the scrollable table body with search match and focus highlights.
func (m Model) viewTable() string {
	tableWidth := m.tableWidth()
	rows := m.visibleRows()
	matchSet := m.searchMatchSet()

	focusedAbsIdx := -1
	if len(m.searchMatches) > 0 && m.searchCursor >= 0 && m.searchCursor < len(m.searchMatches) {
		focusedAbsIdx = m.searchMatches[m.searchCursor]
	}

	curFormat := m.currentTab().DisplayFormat
	cols := m.effectiveColumns()
	colWidths := m.computeColWidths(cols)

	totalRows := len(m.visible)
	effH := m.effectiveTableHeight()
	hasVScroll := totalRows > effH && effH > 1
	thumbH := 1
	thumbTop := 0
	if hasVScroll {
		thumbH = effH * effH / totalRows
		if thumbH < 1 {
			thumbH = 1
		}
		maxOffset := totalRows - effH
		if maxOffset > 0 {
			thumbTop = m.scrollOffset * (effH - thumbH) / maxOffset
		}
		if thumbTop < 0 {
			thumbTop = 0
		}
		if thumbTop+thumbH > effH {
			thumbTop = effH - thumbH
		}
	}

	var lines []string
	for i, r := range rows {
		absIdx := m.scrollOffset + i
		isMatch := matchSet[absIdx]
		isFocused := absIdx == focusedAbsIdx

		isMultiSelected := false
		if m.selectionStart >= 0 && m.selectionEnd >= 0 && m.selectionStart != m.selectionEnd {
			minSel, maxSel := m.selectionStart, m.selectionEnd
			if minSel > maxSel {
				minSel, maxSel = maxSel, minSel
			}
			if absIdx >= minSel && absIdx <= maxSel {
				isMultiSelected = true
			}
		}
		isSelectedRow := absIdx == m.selectedRow
		_, isBookmarked := m.bookmarks[r.ID]

		var rowBg lipgloss.TerminalColor
		hasBg := false
		var renderedPrefix string

		switch {
		case isFocused:
			hasBg = true
			rowBg = colorSelected
			cStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorYellow).Bold(true)
			if isBookmarked {
				bStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorYellow).Bold(true)
				spStyle := lipgloss.NewStyle().Background(rowBg)
				renderedPrefix = cStyle.Render("▶") + bStyle.Render("★") + spStyle.Render(" ")
			} else {
				renderedPrefix = cStyle.Render("▶  ")
			}
		case isMultiSelected:
			hasBg = true
			rowBg = colorSelected
			cStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorAccent).Bold(true)
			if isBookmarked {
				bStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorYellow).Bold(true)
				spStyle := lipgloss.NewStyle().Background(rowBg)
				renderedPrefix = cStyle.Render("▌") + bStyle.Render("★") + spStyle.Render(" ")
			} else {
				renderedPrefix = cStyle.Render("▌  ")
			}
		case isSelectedRow:
			hasBg = true
			rowBg = colorSelected
			cStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorAccent).Bold(true)
			if isBookmarked {
				bStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorYellow).Bold(true)
				spStyle := lipgloss.NewStyle().Background(rowBg)
				renderedPrefix = cStyle.Render("▶") + bStyle.Render("★") + spStyle.Render(" ")
			} else {
				renderedPrefix = cStyle.Render("▶  ")
			}
		case isBookmarked:
			hasBg = true
			rowBg = colorBookmarkBg
			bStyle := lipgloss.NewStyle().Background(rowBg).Foreground(colorYellow).Bold(true)
			spStyle := lipgloss.NewStyle().Background(rowBg)
			renderedPrefix = spStyle.Render(" ") + bStyle.Render("★") + spStyle.Render(" ")
		case isMatch:
			hasBg = true
			rowBg = colorSearchBg
			renderedPrefix = lipgloss.NewStyle().Background(rowBg).Render("   ")
		case r.Fields["level"] == "TX":
			hasBg = true
			rowBg = colorTxBg
			renderedPrefix = lipgloss.NewStyle().Background(rowBg).Render("   ")
		case isUnparsedRow(r, cols, curFormat):
			renderedPrefix = " " + theme.Muted.Render("│") + " "
		default:
			renderedPrefix = "   "
		}

		sCol, eCol, hasCharSel := m.rowCharSelection(absIdx)
		if hasCharSel {
			hasBg = false
			cStyle := lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
			if isBookmarked {
				bStyle := lipgloss.NewStyle().Foreground(colorYellow).Bold(true)
				renderedPrefix = cStyle.Render("▌") + bStyle.Render("★") + " "
			} else {
				renderedPrefix = cStyle.Render("▌  ")
			}
		}

		contentW := tableWidth
		vScrollChar := ""
		if hasVScroll {
			contentW = tableWidth - 1
			if i >= thumbTop && i < thumbTop+thumbH {
				vScrollChar = theme.Accent.Bold(true).Render("█")
			} else {
				vScrollChar = theme.Divider.Render("│")
			}
		}

		availW := contentW - 3
		if availW < 0 {
			availW = 0
		}

		var rowBody string
		if r.IsMarker {
			rowBody = formatMarkerRow(r, availW, hasBg, rowBg)
		} else if isUnparsedRow(r, cols, curFormat) {
			rowBody = formatUnparsedRow(r, availW, hasBg, rowBg, isMatch, m.searchInput.Value, m.searchCaseSensitive, m.searchWholeWord)
			if hasCharSel {
				rowCurCol := -1
				if absIdx == m.selectionEnd {
					rowCurCol = m.cursorCol
				}
				rowBody = applyRowCursor(rowBody, rowCurCol, sCol, eCol)
			} else if isSelectedRow && m.cursorCol >= 0 {
				rowBody = applyRowCursor(rowBody, m.cursorCol, m.charSelStart, m.charSelEnd)
			}
		} else {
			var cellParts []string
			for colIdx, col := range cols {
				val := r.Fields[col.Field]
				switch col.Field {
				case "raw":
					val = r.Raw
				case "message":
					if val == "" {
						val = r.Raw
					}
				case "_len":
					val = FormatByteLen(len(r.Raw))
				case "_hex":
					val = FormatHexBytes(r.Raw)
				case "_bin":
					val = FormatBinaryBits(r.Raw)
				case "_ascii":
					val = FormatASCII(r.Raw)
				}
				var rowDelta time.Duration
				if col.Field == "_delta" || col.Style == "delta" {
					if i > 0 && !rows[i-1].Timestamp.IsZero() && !r.Timestamp.IsZero() {
						rowDelta = r.Timestamp.Sub(rows[i-1].Timestamp)
						val = timing.FormatDelta(rowDelta)
					} else if r.Delta > 0 {
						rowDelta = r.Delta
						val = timing.FormatDelta(rowDelta)
					} else if r.Fields["_delta"] != "" {
						val = r.Fields["_delta"]
					} else {
						val = "---"
					}
				}
				w := 0
				if colIdx < len(colWidths) {
					w = colWidths[colIdx]
				}
				cellText := padOrFlex(sanitizeCellValue(val), w, col.Width == 0)

				cellStyle := theme.ResolveCellStyle(col, val)
				if col.Field == "_delta" || col.Style == "delta" {
					cellStyle = m.resolveDeltaStyle(r, rowDelta)
				}
				if r.Fields["level"] == "TX" && (col.Field == "message" || col.Style == "primary" || col.Field == "raw") {
					cellStyle = cellStyle.Foreground(colorMaple)
				}
				if hasBg {
					cellStyle = cellStyle.Background(rowBg)
				}

				var renderedCell string
				if isMatch && m.searchInput.Value != "" {
					renderedCell = highlightSubstring(cellText, m.searchInput.Value, m.searchCaseSensitive, m.searchWholeWord, cellStyle)
				} else {
					renderedCell = cellStyle.Render(cellText)
				}
				cellParts = append(cellParts, renderedCell)
			}

			sep := "  "
			if hasBg {
				sep = lipgloss.NewStyle().Background(rowBg).Render("  ")
			}

			rowBody = strings.Join(cellParts, sep)
			if hasCharSel {
				rowCurCol := -1
				if absIdx == m.selectionEnd {
					rowCurCol = m.cursorCol
				}
				rowBody = applyRowCursor(rowBody, rowCurCol, sCol, eCol)
			} else if isSelectedRow && m.cursorCol >= 0 {
				rowBody = applyRowCursor(rowBody, m.cursorCol, m.charSelStart, m.charSelEnd)
			}
		}

		slicedBody := ansiCut(rowBody, m.scrollX, availW)
		fullRow := renderedPrefix + slicedBody

		curW := lipgloss.Width(fullRow)
		if curW < contentW {
			rem := contentW - curW
			if hasBg {
				fullRow += lipgloss.NewStyle().Background(rowBg).Render(strings.Repeat(" ", rem))
			} else {
				fullRow += strings.Repeat(" ", rem)
			}
		} else if curW > contentW {
			fullRow = ansiCut(fullRow, 0, contentW)
		}
		fullRow += vScrollChar
		fullRow = clampAndPadVisual(fullRow, tableWidth)

		lines = append(lines, fullRow)
	}

	// Pad remaining vertical space to keep layout stable
	for len(lines) < effH {
		i := len(lines)
		contentW := tableWidth
		vScrollChar := ""
		if hasVScroll {
			contentW = tableWidth - 1
			if i >= thumbTop && i < thumbTop+thumbH {
				vScrollChar = theme.Accent.Bold(true).Render("█")
			} else {
				vScrollChar = theme.Divider.Render("│")
			}
		}
		lines = append(lines, strings.Repeat(" ", contentW)+vScrollChar)
	}

	return strings.Join(lines, "\n")
}

// effectiveTableHeight returns the data row capacity taking into account active bottom drawers.
func (m Model) effectiveTableHeight() int {
	h := m.tableHeight
	if m.mode == modeMarkerPrompt {
		h -= markerDrawerHeight
	} else if m.mode == modeTXInput {
		if len(m.txSuggestions) > 0 {
			h -= txSuggestionsDrawerHeight(len(m.txSuggestions))
		}
		if m.txPreview != "" {
			h--
		}
	}
	if h < minDrawerTableHeight {
		h = minDrawerTableHeight
	}
	return h
}

// visibleRows returns the slice of records currently in the viewport.
func (m Model) visibleRows() []record.Record {
	if len(m.visible) == 0 {
		return nil
	}
	effH := m.effectiveTableHeight()
	end := m.scrollOffset + effH
	if end > len(m.visible) {
		end = len(m.visible)
	}
	if m.scrollOffset >= end {
		return nil
	}
	return m.visible[m.scrollOffset:end]
}

// searchMatchSet returns a set of visible-row indices that are search matches.
func (m Model) searchMatchSet() map[int]bool {
	if len(m.searchMatches) == 0 {
		return nil
	}
	set := make(map[int]bool, len(m.searchMatches))
	for _, idx := range m.searchMatches {
		set[idx] = true
	}
	return set
}

// isUnparsedRow identifies records that are unparsed console output (such as subcommand help tables,
// stack traces, or command responses) that do not contain structured log columns (level, uptime, module).
func isUnparsedRow(r record.Record, cols []record.Column, curFormat DisplayFormat) bool {
	if curFormat != FormatParsed {
		return false
	}
	if r.IsMarker {
		return false
	}
	if r.Fields["level"] == "TX" {
		return false
	}

	// Must have at least one structured column defined in cols (e.g. level, module, uptime)
	hasStructuredCol := false
	for _, col := range cols {
		switch col.Field {
		case "message", "raw", "_delta", "time", "_len", "_hex", "_bin", "_ascii":
			continue
		default:
			hasStructuredCol = true
		}
	}
	if !hasStructuredCol {
		return false
	}

	if r.Fields["_raw"] != "" {
		return true
	}

	// If structured columns exist, verify that all of them are empty in this record
	for _, col := range cols {
		switch col.Field {
		case "message", "raw", "_delta", "time", "_len", "_hex", "_bin", "_ascii":
			continue
		default:
			if r.Fields[col.Field] != "" {
				return false
			}
		}
	}
	return true
}

func formatUnparsedRow(r record.Record, availW int, hasBg bool, rowBg lipgloss.TerminalColor, isMatch bool, searchVal string, matchCase, wholeWord bool) string {
	val := r.Raw
	if val == "" {
		val = r.Fields["message"]
	}
	clean := sanitizeCellValue(serial.ExpandTabs(val, 8))
	cellStyle := theme.Content
	if hasBg && rowBg != nil {
		cellStyle = cellStyle.Background(rowBg)
	}

	if isMatch && searchVal != "" {
		return highlightSubstring(clean, searchVal, matchCase, wholeWord, cellStyle)
	}
	return cellStyle.Render(clean)
}

// resolveDeltaStyle returns the style for a Δt cell. For unfiltered rows whose
// displayed delta matches the record's original ingestion delta, it uses the
// frozen DeltaLevel snapshot so past records never shift colors as the live
// EMA drifts. When filtering changes the adjacent row gap, it classifies the
// recomputed gap dynamically.
func (m Model) resolveDeltaStyle(r record.Record, rowDelta time.Duration) lipgloss.Style {
	if rowDelta <= 0 {
		return theme.Muted
	}
	if r.HasDeltaLevel && (r.Delta == 0 || rowDelta == r.Delta) {
		return theme.DeltaStyle(timing.Level(r.DeltaLevel))
	}
	if m.deltaTracker != nil {
		return theme.DeltaStyle(m.deltaTracker.Classify(rowDelta))
	}
	return theme.Muted
}
