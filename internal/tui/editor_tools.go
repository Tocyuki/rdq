package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/Tocyuki/rdq/internal/runner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type editorPanel int

const (
	panelClosed editorPanel = iota
	panelSchema
	panelComplete
)

type editorChoice struct {
	label, insert string
}

type editorTools struct {
	panel      editorPanel
	menuFilter string
	choices    []editorChoice
	selected   int
}

func (m Model) editorWidth(innerW int) int {
	if m.panel == panelClosed || innerW < 54 {
		return innerW
	}
	return innerW - min(48, max(28, innerW/3))
}

func (m Model) editorView() string {
	if m.panel == panelClosed {
		return m.editor.View()
	}
	inner := max(20, m.width-2)
	width := inner - m.editorWidth(inner)
	if width == 0 {
		return m.editorMenu(inner)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, m.editor.View(), m.editorMenu(width))
}

func (m Model) editorMenu(width int) string {
	height := m.editor.Height()
	lines := make([]string, height)
	title := "Schema"
	if m.panel == panelComplete {
		title = "Complete"
	}
	if m.menuFilter != "" {
		title += " › " + m.menuFilter
	}
	lines[0] = statusKeyStyle.Render(runner.Truncate(runner.EscapeControl(title), width-2))
	count := height - 2
	start := max(0, min(m.selected-count/2, len(m.choices)-count))
	for i := start; i < min(len(m.choices), start+count); i++ {
		label := runner.Truncate(runner.EscapeControl(m.choices[i].label), width-4)
		if i == m.selected {
			lines[1+i-start] = statusKeyStyle.Render("› " + label)
		} else {
			lines[1+i-start] = "  " + label
		}
	}
	if len(m.choices) == 0 {
		lines[1] = "No matches"
		if m.panel == panelSchema && (m.snapshot == nil || len(m.snapshot.Columns) == 0) {
			lines[1] = "No schema yet"
		}
	}
	lines[height-1] = helpDescStyle.Render(runner.Truncate("↑↓ move  ↵ insert  esc close", width-2))
	for i, line := range lines {
		lines[i] = "│ " + line
	}
	return lipgloss.NewStyle().Width(width).Render(strings.Join(lines, "\n"))
}

func (m Model) completionPrefix() (string, string) {
	sql := m.editor.Value()
	line := []rune(sql[:m.editorOffset(sql)])
	end := len(line)
	start := end
	for start > 0 {
		r := line[start-1]
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' && r != '.' && r != '$' {
			break
		}
		start--
	}
	token := string(line[start:end])
	if dot := strings.LastIndexByte(token, '.'); dot >= 0 {
		return token[:dot], token[dot+1:]
	}
	return "", token
}

func (m *Model) refreshEditorTools() {
	if m.panel == panelClosed {
		return
	}
	m.choices = nil
	m.selected = 0
	qualifier := ""
	if m.panel == panelComplete {
		qualifier, m.menuFilter = m.completionPrefix()
	}
	needle := strings.ToLower(m.menuFilter)
	seen := map[string]bool{}
	add := func(label, value string) {
		if m.panel == panelSchema {
			if !strings.Contains(strings.ToLower(label), needle) {
				return
			}
		} else {
			if seen[value] || !strings.HasPrefix(strings.ToLower(value), needle) {
				return
			}
			seen[value] = true
		}
		m.choices = append(m.choices, editorChoice{label, value})
	}
	if m.snapshot != nil {
		lastTable := ""
		for _, c := range m.snapshot.Columns {
			table := c.Table
			if c.Schema != "" {
				table = c.Schema + "." + table
			}
			if table != lastTable {
				switch {
				case m.panel == panelSchema:
					add(table, table)
				case qualifier == "" || strings.EqualFold(c.Schema, qualifier):
					add(c.Table+" · "+c.Schema, c.Table)
				}
				lastTable = table
			}
			if qualifier == "" || strings.EqualFold(c.Table, qualifier) || strings.EqualFold(table, qualifier) {
				add(fmt.Sprintf("%s · %s · %s", c.Name, c.Type, table), c.Name)
			}
		}
	}
	if m.panel == panelComplete && qualifier == "" {
		for _, word := range strings.Fields("SELECT FROM WHERE JOIN LEFT RIGHT INNER OUTER ON AND OR NOT NULL IS IN AS ORDER BY GROUP HAVING LIMIT OFFSET ASC DESC DISTINCT COUNT SUM AVG MIN MAX WITH UNION ALL CASE WHEN THEN ELSE END") {
			add(word, word)
		}
	}
}

func (m *Model) editorToolsKey(msg tea.KeyMsg) (tea.Cmd, bool) {
	if m.focus != focusEditor || m.explainOpen || m.inspecting {
		return nil, false
	}
	if msg.Type == tea.KeyF2 || msg.Type == tea.KeyCtrlAt {
		panel := panelSchema
		if msg.Type == tea.KeyCtrlAt {
			panel = panelComplete
		}
		if m.panel == panel {
			panel = panelClosed
		}
		m.editorTools = editorTools{panel: panel}
		m.layout()
		m.refreshEditorTools()
		return nil, true
	}
	if m.panel == panelClosed {
		return nil, false
	}
	handled := true
	switch msg.Type {
	case tea.KeyUp, tea.KeyDown, tea.KeyPgUp, tea.KeyPgDown:
		delta := 1
		if msg.Type == tea.KeyPgUp || msg.Type == tea.KeyPgDown {
			delta = m.editor.Height() - 2
		}
		if msg.Type == tea.KeyUp || msg.Type == tea.KeyPgUp {
			delta = -delta
		}
		m.selected = max(0, min(len(m.choices)-1, m.selected+delta))
		return nil, true
	case tea.KeyEnter, tea.KeyTab:
		if len(m.choices) == 0 {
			return nil, true
		}
		choice := m.choices[m.selected]
		if m.panel == panelComplete {
			for range m.menuFilter {
				m.editor, _ = m.editor.Update(tea.KeyMsg{Type: tea.KeyBackspace})
			}
		}
		m.editor.InsertString(choice.insert)
	case tea.KeyEsc:
	case tea.KeyRunes, tea.KeySpace, tea.KeyBackspace:
		var cmd tea.Cmd
		if m.panel == panelComplete {
			m.editor, cmd = m.editor.Update(msg)
		} else if msg.Type == tea.KeyBackspace {
			filter := []rune(m.menuFilter)
			m.menuFilter = string(filter[:max(0, len(filter)-1)])
		} else {
			m.menuFilter += string(msg.Runes)
		}
		m.refreshEditorTools()
		return cmd, true
	default:
		handled = false
	}
	m.editorTools = editorTools{}
	m.layout()
	return nil, handled
}
