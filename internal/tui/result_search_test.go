package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	tea "github.com/charmbracelet/bubbletea"
)

func TestSearchAfterExecution(t *testing.T) {
	for _, tc := range []struct {
		name string
		next executeMsg
	}{
		{"failure", executeMsg{Err: errors.New("query failed")}},
		{"replacement", executeMsg{Result: makeResult(1, 1)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var model tea.Model = newModel(nil, target{}, nil, nil, "", "", aws.Config{})
			send := func(msg tea.Msg) { model, _ = model.Update(msg) }
			send(tea.WindowSizeMsg{Width: 120, Height: 40})
			send(executeMsg{Result: searchResult()})
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("tokyo")})
			send(tea.KeyMsg{Type: tea.KeyEnter})
			if model.(Model).searchQuery != "tokyo" {
				t.Fatal("search did not commit")
			}
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("/")})
			send(tc.next)
			m := model.(Model)
			if m.searchOpen || m.searchQuery != "" || m.currentHitCount() != 0 || strings.Contains(strings.ToLower(m.jsonRaw), "tokyo") {
				t.Errorf("previous search remains: open=%v query=%q hits=%d", m.searchOpen, m.searchQuery, m.currentHitCount())
			}
		})
	}
}
