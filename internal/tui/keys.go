package tui

import "github.com/charmbracelet/bubbles/key"

// keyMap groups the TUI keybindings so the bubbles help component can render
// them automatically and tests can introspect the bindings.
type keyMap struct {
	Run              key.Binding
	RunPaged         key.Binding
	Schema           key.Binding
	Complete         key.Binding
	Format           key.Binding
	Statement        key.Binding
	Refresh          key.Binding
	Focus            key.Binding
	ToggleView       key.Binding
	Inspect          key.Binding
	History          key.Binding
	Ask              key.Binding
	Assist           key.Binding
	SwitchModel      key.Binding
	ModelOnly        key.Binding
	SwitchLanguage   key.Binding
	SwitchTarget     key.Binding
	SwitchSecret     key.Binding
	SwitchProfile    key.Binding
	ToggleProduction key.Binding
	ToggleReadOnly   key.Binding
	EditAictx        key.Binding
	ExportCSV        key.Binding
	Clear            key.Binding
	Help             key.Binding
	Quit             key.Binding
}

func defaultKeyMap() keyMap {
	return keyMap{
		Schema:    key.NewBinding(key.WithKeys("f2"), key.WithHelp("F2", "schema")),
		Complete:  key.NewBinding(key.WithKeys("ctrl+@"), key.WithHelp("^Space", "complete")),
		Format:    key.NewBinding(key.WithKeys("f3"), key.WithHelp("F3", "format")),
		Statement: key.NewBinding(key.WithKeys("f4"), key.WithHelp("F4", "run statement")),
		Refresh:   key.NewBinding(key.WithKeys("f12"), key.WithHelp("F12", "refresh schema")),
		Run: key.NewBinding(
			key.WithKeys("f5", "ctrl+r"),
			key.WithHelp("F5/^R", "run"),
		),
		RunPaged: key.NewBinding(
			key.WithKeys("f10"),
			key.WithHelp("F10", "page"),
		),
		Focus: key.NewBinding(
			key.WithKeys("tab"),
			key.WithHelp("tab", "focus"),
		),
		ToggleView: key.NewBinding(
			key.WithKeys("ctrl+j"),
			key.WithHelp("^J", "table/json"),
		),
		Inspect: key.NewBinding(
			key.WithKeys("enter"),
			key.WithHelp("enter", "inspect row"),
		),
		History: key.NewBinding(
			key.WithKeys("ctrl+h"),
			key.WithHelp("^H", "history"),
		),
		Ask: key.NewBinding(
			key.WithKeys("ctrl+g"),
			key.WithHelp("^G", "edit SQL with AI"),
		),
		Assist: key.NewBinding(
			key.WithKeys("f6"),
			key.WithHelp("F6", "review / analyze / explain"),
		),
		ModelOnly: key.NewBinding(key.WithKeys("f11"), key.WithHelp("F11", "model")),
		SwitchModel: key.NewBinding(
			key.WithKeys("ctrl+o"),
			key.WithHelp("^O", "AI provider"),
		),
		SwitchLanguage: key.NewBinding(
			key.WithKeys("ctrl+l"),
			key.WithHelp("^L", "switch language"),
		),
		SwitchTarget: key.NewBinding(
			key.WithKeys("ctrl+t"),
			key.WithHelp("^T", "switch cluster"),
		),
		SwitchSecret: key.NewBinding(
			key.WithKeys("ctrl+\\"),
			key.WithHelp("^\\", "switch secret"),
		),
		SwitchProfile: key.NewBinding(
			key.WithKeys("ctrl+p"),
			key.WithHelp("^P", "switch profile"),
		),
		ToggleProduction: key.NewBinding(
			key.WithKeys("f7"),
			key.WithHelp("F7", "toggle production flag"),
		),
		ToggleReadOnly: key.NewBinding(
			key.WithKeys("f8"),
			key.WithHelp("F8", "toggle read-only mode"),
		),
		EditAictx: key.NewBinding(
			key.WithKeys("f9"),
			key.WithHelp("F9", "edit AI context"),
		),
		ExportCSV: key.NewBinding(
			key.WithKeys("ctrl+e"),
			key.WithHelp("^E", "export csv"),
		),
		Clear: key.NewBinding(
			key.WithKeys("esc"),
			key.WithHelp("esc", "clear"),
		),
		Help: key.NewBinding(
			key.WithKeys("?"),
			key.WithHelp("?", "help"),
		),
		Quit: key.NewBinding(
			key.WithKeys("ctrl+c"),
			key.WithHelp("^C", "quit"),
		),
	}
}

// ShortHelp / FullHelp implement bubbles/help.KeyMap so the help bar can
// render the bindings in compact and expanded forms.
//
// EditAictx (F9) is intentionally absent from ShortHelp: AI context is a
// "set up once, forget" action, and the compact bar is already crowded
// at narrow widths. Users who want it can press `?` to expand into
// FullHelp, where it lives next to Ask / Assist.
func (k keyMap) ShortHelp() []key.Binding {
	return []key.Binding{k.Help, k.Run, k.RunPaged, k.Schema, k.Complete, k.Format, k.Statement, k.Ask, k.Quit}
}

func (k keyMap) FullHelp() [][]key.Binding {
	return [][]key.Binding{
		{k.Run, k.RunPaged, k.Focus, k.ToggleView, k.Inspect},
		{k.Schema, k.Complete, k.Format, k.Statement, k.Refresh},
		{k.Ask, k.Assist, k.EditAictx, k.SwitchModel, k.ModelOnly, k.SwitchLanguage},
		{k.SwitchProfile, k.SwitchTarget, k.SwitchSecret, k.ToggleProduction, k.ToggleReadOnly},
		{k.History, k.ExportCSV, k.Clear, k.Help, k.Quit},
	}
}
