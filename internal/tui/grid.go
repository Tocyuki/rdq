package tui

import (
	"bytes"
	"encoding/json"

	"slices"
	"strings"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type resultGrid struct {
	row, top, colCursor int
	pinned              int // one-based, zero means unpinned
	columnFilter        string
	columns             []int
	filterInput         *textinput.Model
	cellPreview         bool
	body                string
}

func (m *Model) resetResultView() {
	m.resultGrid = resultGrid{}
	m.jsonRaw, m.jsonColored = "", ""
	m.jsonView.SetContent("")
	m.jsonView.SetXOffset(0)
	m.inspectorVP.SetContent("")
}

func (m *Model) gridKey(msg tea.KeyMsg) tea.Cmd {
	if m.result == nil || m.executing || m.explainExecuting || m.lastErr != nil {
		return nil
	}
	k := msg.String()
	height := max(1, m.jsonView.Height-2)
	pos := slices.Index(m.columns, m.colCursor)
	switch k {
	case "p":
		if m.pinned == m.colCursor+1 {
			m.pinned = 0
		} else {
			m.pinned = m.colCursor + 1
		}
	case "C":
		in := textinput.New()
		in.Prompt = "Columns: "
		in.Placeholder = "substring · empty to show all"
		in.SetValue(m.columnFilter)
		in.Width = max(10, m.width-35)
		m.filterInput = &in
		return in.Focus()
	case "v":
		if len(m.result.Rows) == 0 || len(m.columns) == 0 {
			return nil
		}
		text := m.selectedCellText()
		var pretty bytes.Buffer
		if json.Indent(&pretty, []byte(text), "", "  ") == nil {
			text = pretty.String()
		}
		lines := strings.Split(text, "\n")
		for i, line := range lines {
			lines[i] = runner.EscapeControl(line)
		}
		m.inspectorVP.SetContent(strings.Join(lines, "\n"))
		m.inspectorVP.GotoTop()
		m.inspectorVP.SetXOffset(0)
		m.inspectedRow = m.row
		m.inspecting, m.cellPreview = true, true
		return nil
	case "c", "t":
		if k == "t" {
			var b strings.Builder
			err := m.result.WriteTSV(&b)
			m.copyPayload(b.String(), "result TSV", err)
		} else if text := m.selectedCellText(); text != "" {
			m.copyPayload(text, "cell", nil)
		} else {
			m.flashMessage = "nothing to copy"
		}
		if m.flashMessage != "" {
			return m.scheduleFlashClear()
		}
		return nil
	case "h", "left":
		pos--
	case "l", "right":
		pos++
	case "0", "home":
		pos = 0
	case "$", "end":
		pos = len(m.columns) - 1
	case "j", "down":
		m.row++
	case "k", "up":
		m.row--
	case "b", "pgup":
		m.row -= height
	case "f", "pgdown", " ":
		m.row += height
	case "u", "ctrl+u":
		m.row -= max(1, height/2)
	case "d", "ctrl+d":
		m.row += max(1, height/2)
	case "g":
		m.row = 0
	case "G":
		m.row = len(m.result.Rows) - 1
	default:
		return nil
	}
	if pos >= 0 && pos < len(m.columns) {
		m.colCursor = m.columns[pos]
	}
	m.refreshTable()
	return nil
}

func (m *Model) filterKey(msg tea.KeyMsg) tea.Cmd {
	switch msg.String() {
	case "ctrl+c":
		return tea.Quit
	case "esc":
		m.filterInput = nil
	case "enter":
		q := strings.TrimSpace(m.filterInput.Value())
		cols := matchingColumns(m.result.Columns, q)
		if len(cols) == 0 {
			m.filterInput.Prompt = "No matches · columns: "
			return nil
		}
		m.filterInput = nil
		m.columnFilter = q
		m.columns = cols
		if !slices.Contains(cols, m.pinned-1) {
			m.pinned = 0
		}
		m.clearSearch()
	default:
		var cmd tea.Cmd
		*m.filterInput, cmd = m.filterInput.Update(msg)
		return cmd
	}
	return nil
}

func matchingColumns(names []string, columnFilter string) []int {
	lower := strings.ToLower(columnFilter)
	var cols []int
	for i, name := range names {
		if lower == "" || strings.Contains(strings.ToLower(name), lower) {
			cols = append(cols, i)
		}
	}
	return cols
}

type gridColumn struct{ index, width int }

func (m *Model) visibleColumns() []gridColumn {
	widths := m.result.Widths()
	available := max(1, m.width-2)
	var visible []gridColumn
	pin := m.pinned - 1
	add := func(c, w int) {
		visible = append(visible, gridColumn{c, w})
		available -= w
	}
	if pin >= 0 && pin != m.colCursor && available >= 10 {
		add(pin, min(widths[pin]+3, available/2))
	}
	add(m.colCursor, min(available, widths[m.colCursor]+3))
	pos := slices.Index(m.columns, m.colCursor)
	for _, step := range []int{1, -1} {
		for i := pos + step; i >= 0 && i < len(m.columns); i += step {
			c := m.columns[i]
			if c == pin {
				continue
			}
			w := widths[c] + 3
			if w > available {
				break
			}
			add(c, w)
		}
	}
	slices.SortFunc(visible, func(a, b gridColumn) int {
		if a.index == b.index {
			return 0
		}
		if a.index == pin {
			return -1
		}
		if b.index == pin {
			return 1
		}
		return a.index - b.index
	})
	return visible
}

var (
	gridHeader   = lipgloss.NewStyle().Foreground(colorAccent).Bold(true)
	selectedCell = lipgloss.NewStyle().Background(colorAccent).Foreground(lipgloss.Color("0")).Bold(true)
	nullCell     = lipgloss.NewStyle().Foreground(colorMuted).Italic(true)
)

func (m *Model) refreshTable() {
	if m.result == nil || len(m.result.Columns) == 0 {
		m.body = ""
		return
	}
	if m.columnFilter == "" && len(m.columns) != len(m.result.Columns) {
		m.columns = matchingColumns(m.result.Columns, "")
	}
	if !slices.Contains(m.columns, m.colCursor) {
		m.colCursor = m.columns[0]
	}
	height := max(1, m.jsonView.Height-2)
	m.row = max(0, min(m.row, len(m.result.Rows)-1))
	m.top = max(0, min(max(m.top, m.row-height+1), m.row, len(m.result.Rows)-height))
	visible := m.visibleColumns()
	hit := m.currentTableHit()
	var b strings.Builder
	for _, c := range visible {
		prefix := "  "
		if c.index == m.colCursor {
			prefix = "▸ "
		}
		if c.index == m.pinned-1 {
			prefix = "◆ "
		}
		name := runner.EscapeControl(m.result.Columns[c.index])
		label := runner.Truncate(prefix+name, c.width-1)
		b.WriteString(gridHeader.Render(label))
		b.WriteString(strings.Repeat(" ", c.width-lipgloss.Width(label)))
	}
	b.WriteByte('\n')
	b.WriteString(nullCell.Render(strings.Repeat("─", max(0, m.width-2))))
	for i := m.top; i < min(m.top+height, len(m.result.Rows)); i++ {
		b.WriteByte('\n')
		for _, c := range visible {
			var value any
			if c.index < len(m.result.Rows[i]) {
				value = m.result.Rows[i][c.index]
			}
			text := runner.Truncate(runner.FormatCell(value), c.width-3)
			if m.searchQuery != "" {
				text = highlightCell(text, m.searchQuery, hit, i, c.index)
			}
			padding := strings.Repeat(" ", max(0, c.width-2-lipgloss.Width(text)))
			if i == m.row && c.index == m.colCursor {
				style := selectedCell
				if value == nil {
					style = style.Italic(true)
				}
				b.WriteString(style.Render("› " + text + padding))
			} else {
				b.WriteString("  ")
				if value == nil {
					text = nullCell.Render(text)
				}
				b.WriteString(text)
				b.WriteString(padding)
			}
		}
	}
	m.body = b.String()
}
