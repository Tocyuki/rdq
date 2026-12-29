package tui

import (
	"os"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	tea "github.com/charmbracelet/bubbletea"
)

// Exercise the real CLIs and Bubble Tea picker without sending a prompt.
func TestLiveModelDiscovery(t *testing.T) {
	if os.Getenv("RDQ_TEST_LIVE_MODELS") != "1" {
		t.Skip("requires configured CLIs")
	}
	for _, provider := range []providerItem{codexChoice, piChoice} {
		t.Run(provider.Title(), func(t *testing.T) {
			m := newModel(nil, target{}, nil, nil, "", "English", aws.Config{})
			m.width, m.height = 110, 40
			m.layout()
			send := func(msg tea.Msg) tea.Cmd {
				next, cmd := m.Update(msg)
				m = next.(Model)
				return cmd
			}
			send(tea.KeyMsg{Type: tea.KeyCtrlO})
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(provider.Title())})
			cmd := send(tea.KeyMsg{Type: tea.KeyEnter})
			if cmd == nil {
				t.Fatal("missing discovery command")
			}
			result := cmd().(modelsLoadedMsg)
			if result.err != nil || len(result.models) == 0 {
				t.Fatalf("discovery: %v, %d models", result.err, len(result.models))
			}
			send(result)
			id := result.models[0].ID
			send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(id)})
			if len(m.modelList.VisibleItems()) == 0 || m.View() == "" {
				t.Fatal("missing results")
			}
			send(tea.KeyMsg{Type: tea.KeyEnter})
			if m.modelPickerOpen || m.aiModel() != id || m.ai.Provider != string(provider) {
				t.Fatalf("wanted %s, got %s", id, m.aiModel())
			}
			t.Logf("%d models, selected %s", len(result.models), id)
		})
	}
}
