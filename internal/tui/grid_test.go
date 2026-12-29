package tui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestGridNavigation(t *testing.T) {
	m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
	var copied string
	m.writeClipboard = func(s string) error { copied = s; return nil }
	send := func(msg tea.Msg) { next, _ := m.Update(msg); m = next.(Model) }
	keys := func(s string) {
		for _, k := range s {
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{k}})
		}
	}
	send(tea.WindowSizeMsg{Width: 80, Height: 24})
	rows := makeResult(18, 2000)
	rows.Rows[1999][17] = "{\"text\":\"東京\"}"
	rows.Rows[1999][0] = nil
	send(executeMsg{Result: rows})
	keys("jlc")
	if copied != "v1_1" {
		t.Fatalf("horizontal move changed row: %q", copied)
	}
	keys("Gp$")
	send(tea.WindowSizeMsg{Width: 60, Height: 24})
	if v := m.View(); !strings.Contains(v, "v1999_1") || !strings.Contains(v, "東京") || strings.Contains(v, "v0_") || lipgloss.Height(v) > 24 || lipgloss.Width(v) > 60 {
		t.Fatalf("grid %dx%d\n%s", lipgloss.Width(v), lipgloss.Height(v), v)
	}
	keys("vyy")
	if copied != rows.Rows[1999][17] || !strings.Contains(m.renderResults(), `"text": "東京"`) {
		t.Fatal(m.renderResults())
	}
	send(tea.KeyMsg{Type: tea.KeyEsc})
	keys("Ccol0")
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if view := m.renderResults(); !strings.Contains(view, "NULL") || strings.Contains(view, "col17") {
		t.Fatal(view)
	}
	keys("c")
	if copied != "NULL" {
		t.Fatal(copied)
	}
	keys("/東京")
	send(tea.KeyMsg{Type: tea.KeyEnter})
	if m.currentHitCount() != 0 || m.jsonRaw != "" || m.jsonColored != "" {
		t.Fatal("table search scanned hidden columns or built JSON")
	}
	send(tea.KeyMsg{Type: tea.KeyCtrlJ})
	if m.currentHitCount() != 1 || !strings.Contains(m.renderResults(), "東京") {
		t.Fatal(m.renderResults())
	}
	send(tea.KeyMsg{Type: tea.KeyCtrlJ})
	send(executeMsg{Result: makeResult(2, 2)})
	keys("t")
	if copied != "col0\tcol1\nv0_0\tv0_1\nv1_0\tv1_1\n" {
		t.Fatalf("tsv: %q", copied)
	}
	keys("c")
	if copied != "v0_0" {
		t.Fatal("new result should reset position")
	}
}

func TestLayoutBounds(t *testing.T) {
	for _, width := range []int{40, 80, 120} {
		m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
		m.isProduction = true
		for _, msg := range []tea.Msg{tea.WindowSizeMsg{Width: width, Height: 24}, executeMsg{Result: makeResult(5, 50)}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")}} {
			next, _ := m.Update(msg)
			m = next.(Model)
			view := m.View()
			if lipgloss.Width(view) > width || lipgloss.Height(view) > 24 {
				t.Errorf("want %dx24, got %dx%d\n%s", width, lipgloss.Width(view), lipgloss.Height(view), view)
			}
		}
	}
}

func BenchmarkGridMove(b *testing.B) {
	for _, n := range []int{100, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			m := newModel(nil, target{}, nil, nil, "", "", aws.Config{})
			m.width, m.height = 100, 32
			m.layout()
			result := makeResult(10, n)
			for _, row := range result.Rows {
				for c := range row {
					row[c] = "same width"
				}
			}
			result.Rows[0][0] = "first"
			result.Rows[0][1] = "second"
			next, _ := m.Update(executeMsg{Result: result})
			keys := []tea.KeyMsg{{Type: tea.KeyRunes, Runes: []rune("l")}, {Type: tea.KeyRunes, Runes: []rune("h")}}
			i := 0
			for b.Loop() {
				next, _ = next.Update(keys[i])
				view := next.View()
				if !strings.Contains(view, []string{"› second", "› first"}[i]) {
					b.Fatal("wrong selection")
				}
				i = 1 - i
			}
		})
	}
}
