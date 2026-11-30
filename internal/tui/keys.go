package tui

import "github.com/charmbracelet/bubbles/key"

// keyMap holds all keyboard bindings for the application.
type keyMap struct {
	Search           key.Binding
	Filter           key.Binding
	FilterPresets    key.Binding
	Clear            key.Binding
	Pause            key.Binding
	ScrollUp         key.Binding
	ScrollDown       key.Binding
	PageUp           key.Binding
	PageDown         key.Binding
	GoToBottom       key.Binding
	GoToTop          key.Binding
	Port             key.Binding
	Reconnect        key.Binding
	Disconnect       key.Binding
	Settings         key.Binding
	SaveLog          key.Binding
	NextMatch        key.Binding
	PrevMatch        key.Binding
	Confirm          key.Binding
	Cancel           key.Binding
	ToggleTimestamp  key.Binding
	ProfileSwitch    key.Binding
	Columns          key.Binding
	NextTab          key.Binding
	PrevTab          key.Binding
	NewTab           key.Binding
	CloseTab         key.Binding
	ToggleBookmark   key.Binding
	AddMarker        key.Binding
	NextBookmark     key.Binding
	PrevBookmark     key.Binding
	BookmarksOnly    key.Binding
	SplitVertical    key.Binding
	SplitHorizontal  key.Binding
	SwitchPane       key.Binding
	ToggleSyncScroll key.Binding
	ToggleFormat     key.Binding
	ScrollLeft       key.Binding
	ScrollRight      key.Binding
	CursorLeft       key.Binding
	CursorRight      key.Binding
	CharSelectLeft   key.Binding
	CharSelectRight  key.Binding
	CopyRow          key.Binding
	CopyRaw          key.Binding
	SelectUp         key.Binding
	SelectDown       key.Binding
	SelectAll        key.Binding
	TimeJump         key.Binding
	ViewDetail       key.Binding
	Help             key.Binding
	Game             key.Binding
	SendTX           key.Binding
	ShellPassthrough key.Binding
	AutoPoll         key.Binding
	Quit             key.Binding
}

// defaultKeyMap returns the standard key bindings.
func defaultKeyMap() keyMap {
	return keyMap{
		CopyRow: key.NewBinding(
			key.WithKeys("y"),
			key.WithHelp("y", "copy row"),
		),
		CopyRaw: key.NewBinding(
			key.WithKeys("Y"),
			key.WithHelp("Y", "copy raw"),
		),
		SelectUp: key.NewBinding(
			key.WithKeys("shift+up", "K"),
			key.WithHelp("Shift+↑/K", "expand selection up"),
		),
		SelectDown: key.NewBinding(
			key.WithKeys("shift+down"),
			key.WithHelp("Shift+↓", "expand selection down"),
		),
		SelectAll: key.NewBinding(
			key.WithKeys("ctrl+a"),
			key.WithHelp("Ctrl+A", "select all"),
		),
		TimeJump: key.NewBinding(
			key.WithKeys("J"),
			key.WithHelp("J", "jump to time"),
		),
		Search: key.NewBinding(
			key.WithKeys("ctrl+f"),
			key.WithHelp("Ctrl+F", "search"),
		),
		Filter: key.NewBinding(
			key.WithKeys("f"),
			key.WithHelp("f", "filter"),
		),
		FilterPresets: key.NewBinding(
			key.WithKeys("F", "ctrl+p"),
			key.WithHelp("F", "filter presets"),
		),
		Clear: key.NewBinding(
			key.WithKeys("c"),
			key.WithHelp("c", "clear"),
		),
		Pause: key.NewBinding(
			key.WithKeys(" ", "space"),
			key.WithHelp("Space", "pause/resume follow"),
		),
		ScrollUp: key.NewBinding(
			key.WithKeys("up", "k"),
			key.WithHelp("↑/k", "scroll up"),
		),
		ScrollDown: key.NewBinding(
			key.WithKeys("down", "j"),
			key.WithHelp("↓/j", "scroll down"),
		),
		ScrollLeft: key.NewBinding(
			key.WithKeys("{"),
			key.WithHelp("{", "pan left"),
		),
		ScrollRight: key.NewBinding(
			key.WithKeys("}"),
			key.WithHelp("}", "pan right"),
		),
		CursorLeft: key.NewBinding(
			key.WithKeys("left", "h"),
			key.WithHelp("←/h", "cursor left"),
		),
		CursorRight: key.NewBinding(
			key.WithKeys("right", "l"),
			key.WithHelp("→/l", "cursor right"),
		),
		CharSelectLeft: key.NewBinding(
			key.WithKeys("shift+left"),
			key.WithHelp("Shift+←", "select char left"),
		),
		CharSelectRight: key.NewBinding(
			key.WithKeys("shift+right"),
			key.WithHelp("Shift+→", "select char right"),
		),
		PageUp: key.NewBinding(
			key.WithKeys("pgup", "ctrl+u"),
			key.WithHelp("PgUp/Ctrl+U", "page up"),
		),
		PageDown: key.NewBinding(
			key.WithKeys("pgdown", "ctrl+d"),
			key.WithHelp("PgDn/Ctrl+D", "page down"),
		),
		GoToTop: key.NewBinding(
			key.WithKeys("g", "home"),
			key.WithHelp("g/Home", "go to top"),
		),
		GoToBottom: key.NewBinding(
			key.WithKeys("G", "end"),
			key.WithHelp("G/End", "go to bottom (follow)"),
		),

		Port: key.NewBinding(
			key.WithKeys("p"),
			key.WithHelp("p", "serial port"),
		),
		Reconnect: key.NewBinding(
			key.WithKeys("r"),
			key.WithHelp("r", "reconnect"),
		),
		Disconnect: key.NewBinding(
			key.WithKeys("D"),
			key.WithHelp("D", "disconnect"),
		),
		Settings: key.NewBinding(
			key.WithKeys(",", "C"),
			key.WithHelp(",", "settings"),
		),
		SaveLog: key.NewBinding(
			key.WithKeys("s"),
			key.WithHelp("s", "save log"),
		),
		NextMatch: key.NewBinding(
			key.WithKeys("n"),
			key.WithHelp("n", "next match"),
		),
		PrevMatch: key.NewBinding(
			key.WithKeys("N"),
			key.WithHelp("N", "prev match"),
		),
		Confirm: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("Enter", "confirm"),
		),
		Cancel: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("Esc", "cancel"),
		),
		ToggleTimestamp: key.NewBinding(
			key.WithKeys("t"),
			key.WithHelp("t", "toggle timestamp"),
		),
		ProfileSwitch: key.NewBinding(
			key.WithKeys("P"),
			key.WithHelp("P", "profile"),
		),
		Columns: key.NewBinding(
			key.WithKeys("o", "O", "ctrl+o"),
			key.WithHelp("o", "columns"),
		),
		NextTab: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("Tab", "next tab"),
		),
		PrevTab: key.NewBinding(
			key.WithKeys("shift+tab", "backtab"),
			key.WithHelp("Shift+Tab", "prev tab"),
		),
		NewTab: key.NewBinding(
			key.WithKeys("ctrl+t"),
			key.WithHelp("Ctrl+T", "new tab"),
		),
		CloseTab: key.NewBinding(
			key.WithKeys("ctrl+w"),
			key.WithHelp("Ctrl+W", "close tab"),
		),
		ToggleBookmark: key.NewBinding(
			key.WithKeys("b"),
			key.WithHelp("b", "bookmark row"),
		),
		AddMarker: key.NewBinding(
			key.WithKeys("m", "M"),
			key.WithHelp("m", "marker note"),
		),
		NextBookmark: key.NewBinding(
			key.WithKeys("]"),
			key.WithHelp("]", "next bookmark"),
		),
		PrevBookmark: key.NewBinding(
			key.WithKeys("["),
			key.WithHelp("[", "prev bookmark"),
		),
		BookmarksOnly: key.NewBinding(
			key.WithKeys("B"),
			key.WithHelp("B", "show bookmarked only"),
		),
		SplitVertical: key.NewBinding(
			key.WithKeys("|"),
			key.WithHelp("|", "split vertical"),
		),
		SplitHorizontal: key.NewBinding(
			key.WithKeys("_"),
			key.WithHelp("_", "split horizontal"),
		),
		SwitchPane: key.NewBinding(
			key.WithKeys("w"),
			key.WithHelp("w", "switch pane"),
		),
		ToggleSyncScroll: key.NewBinding(
			key.WithKeys("S"),
			key.WithHelp("S", "toggle sync scroll"),
		),
		ToggleFormat: key.NewBinding(
			key.WithKeys("x", "X"),
			key.WithHelp("x", "toggle format"),
		),
		ViewDetail: key.NewBinding(
			key.WithKeys("enter", "v"),
			key.WithHelp("Enter/v", "row detail"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Game: key.NewBinding(
			key.WithKeys("ctrl+g"),
			key.WithHelp("^G", "mini-game"),
		),
		SendTX: key.NewBinding(
			key.WithKeys("i", ":"),
			key.WithHelp("i", "send"),
		),
		ShellPassthrough: key.NewBinding(
			key.WithKeys("I", "ctrl+i"),
			key.WithHelp("I", "shell passthrough"),
		),
		AutoPoll: key.NewBinding(
			key.WithKeys("T"),
			key.WithHelp("T", "auto-poll TX"),
		),
		Quit: key.NewBinding(
			key.WithKeys("q", "ctrl+c"),
			key.WithHelp("q", "quit"),
		),
	}
}
