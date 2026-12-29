package tui

import (
	"strings"
	"testing"

	"github.com/Tocyuki/rdq/internal/schema"
	"github.com/aws/aws-sdk-go-v2/aws"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestEditorTools(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	m.width, m.height = 100, 35
	m.layout()
	press := func(key tea.KeyType, runes string) {
		t.Helper()
		next, _ := m.Update(tea.KeyMsg{Type: key, Runes: []rune(runes)})
		m = next.(Model)
	}
	press(tea.KeyF2, "")
	if !strings.Contains(m.editorView(), "No schema yet") {
		t.Fatal(m.editorView())
	}
	m.snapshot = &schema.Snapshot{Columns: []schema.Column{
		{Schema: "public", Table: "accounts", Name: "account_id", Type: "integer"},
		{Schema: "public", Table: "users", Name: "email", Type: "text"},
	}}
	m.refreshEditorTools()
	press(tea.KeyRunes, "USER")
	view := m.editorView()
	if !strings.Contains(view, "public.users") || !strings.Contains(view, "email") || strings.Contains(view, "accounts") || lipgloss.Width(view) > m.width-2 || lipgloss.Height(view) != m.editor.Height() {
		t.Fatalf("filtered schema %dx%d: %q", lipgloss.Width(view), lipgloss.Height(view), view)
	}
	press(tea.KeyEnter, "")
	if m.editor.Value() != "public.users" {
		t.Fatal(m.editor.Value())
	}
	m.editor.SetValue("SELECT 日本語, users.E FROM users")
	m.editor.SetCursor(len([]rune("SELECT 日本語, users.E")))
	press(tea.KeyCtrlAt, "")
	press(tea.KeyRunes, "m")
	press(tea.KeyTab, "")
	if m.editor.Value() != "SELECT 日本語, users.email FROM users" {
		t.Fatal(m.editor.Value())
	}
	m.width = 40
	m.layout()
	m.editor.SetValue("sel")
	m.editor.CursorEnd()
	press(tea.KeyCtrlAt, "")
	if view := m.editorView(); !strings.Contains(view, "SELECT") || lipgloss.Width(view) > 38 {
		t.Fatal(view)
	}
	press(tea.KeyEsc, "")
	if m.editor.Value() != "sel" || strings.Contains(m.editorView(), "Complete") {
		t.Fatal(m.editorView())
	}
	press(tea.KeyCtrlAt, "")
	press(tea.KeyEnter, "")
	if m.editor.Value() != "SELECT" {
		t.Fatal(m.editor.Value())
	}
}
