package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/Tocyuki/rdq/internal/runner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *Model) editorOffset(sql string) int {
	start := 0
	for range m.editor.Line() {
		start += strings.IndexByte(sql[start:], '\n') + 1
	}
	info := m.editor.LineInfo()
	for range info.StartColumn + info.ColumnOffset {
		_, width := utf8.DecodeRuneInString(sql[start:])
		start += width
	}
	return start
}

func (m *Model) currentStatement() (string, error) {
	sql := m.editor.Value()
	return runner.StatementAt(sql, m.editorOffset(sql))
}

func (m *Model) formatEditor() tea.Cmd {
	sql := m.editor.Value()
	formatted, err := runner.FormatSQL(sql)
	if err != nil {
		m.flashMessage = err.Error()
	} else if formatted == sql {
		m.flashMessage = "SQL already formatted"
	} else {
		candidate := m.editor
		candidate.SetValue(formatted)
		if candidate.Value() != formatted {
			m.flashMessage = "Formatted SQL exceeds editor capacity"
		} else {
			prefix := formatted[:m.editorOffset(sql)]
			row := strings.Count(prefix, "\n")
			for candidate.Line() > row {
				candidate.CursorStart()
				candidate.CursorUp()
			}
			candidate.SetCursor(utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]))
			m.editor = candidate
			m.flashMessage = "SQL formatted"
		}
	}
	return m.scheduleFlashClear()
}
