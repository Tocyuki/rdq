package tui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/Tocyuki/rdq/internal/bedrock"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// Keep the search visible even when no model matches. FilterApplied
// preserves the selection highlight while the user types.
func (m Model) modelPickerView() string {
	l := *m.modelList
	if query := l.FilterValue(); query != "" {
		l.Title = fmt.Sprintf("Search › %s  ·  %d/%d", query, len(l.VisibleItems()), len(l.Items()))
	}
	return l.View()
}

type piGroup string

func (p piGroup) Title() string       { return string(p) }
func (p piGroup) FilterValue() string { return string(p) }
func (p piGroup) Description() string { return "Browse Pi models" }

func (m *Model) discoverModels(provider providerItem) tea.Cmd {
	if provider == "" {
		provider = bedrockChoice
	}
	m.pickingProvider = provider
	m.modelLoadID++
	m.setModelItems("Loading "+provider.Title()+" models… (Esc to cancel)", nil, 0)
	cfg := m.ai
	cfg.Provider = string(provider)
	client, _ := cfg.External()
	if client == nil {
		if m.bedrockClient == nil {
			m.showModels(modelsLoadedMsg{err: errors.New("Bedrock client is not configured")})
			return nil
		}
		client = m.bedrockClient
	}
	return loadModelsCmd(client, m.modelLoadID)
}

func (m *Model) setModelItems(title string, items []list.Item, selected int) {
	m.modelList.Title = title
	m.modelList.ResetFilter()
	m.modelList.SetItems(items)
	m.modelList.ResetSelected()
	if selected > 0 {
		m.modelList.Select(selected)
	}
}

func (m *Model) showModels(msg modelsLoadedMsg) tea.Cmd {
	if msg.err != nil || len(msg.models) == 0 {
		if msg.err == nil {
			msg.err = errors.New("no available models")
		}
		m.lastErr = fmt.Errorf("list %s models: %w", m.pickingProvider.Title(), msg.err)
		m.modelPickerOpen = false
		m.pendingAsk = false
		m.pendingAssist = nil
		m.pendingAskPrompt = ""
		return nil
	}
	if m.autoModel {
		current := m.bedrockModel
		switch m.pickingProvider {
		case codexChoice:
			current = m.ai.CodexModel
		case piChoice:
			current = m.ai.PiModel
		}
		for _, model := range msg.models {
			if model.ID == current {
				return m.selectAI(m.pickingProvider, current)
			}
		}
		// Avoid silently moving an existing Pi conversation to a different endpoint.
		if m.pickingProvider != piChoice || current == "" {
			return m.selectAI(m.pickingProvider, msg.models[0].ID)
		}
	}
	switch m.pickingProvider {
	case piChoice:
		m.piGroups = make(map[string][]bedrock.ModelInfo)
		var groups []list.Item
		current, _, _ := strings.Cut(m.ai.PiModel, "/")
		selected := 0
		for _, model := range msg.models {
			group, _, _ := strings.Cut(model.ID, "/")
			if _, exists := m.piGroups[group]; !exists {
				if group == current {
					selected = len(groups)
				}
				groups = append(groups, piGroup(group))
			}
			m.piGroups[group] = append(m.piGroups[group], model)
		}
		if current == "" && m.modelOnly {
			current = string(groups[0].(piGroup))
		}
		if m.autoModel && len(m.piGroups[current]) > 0 {
			return m.selectAI(piChoice, m.piGroups[current][0].ID)
		}
		if m.modelOnly && len(m.piGroups[current]) > 0 {
			m.showModelItems(m.piGroups[current], m.ai.PiModel)
			return nil
		}
		// Provider rows narrow the search. Appending model rows also lets
		// users search across Pi providers immediately by model name or ID.
		for _, model := range msg.models {
			groups = append(groups, modelItem{model: model})
		}
		m.setModelItems("Pi · choose provider or type to search all models", groups, selected)
	case codexChoice:
		m.showModelItems(msg.models, m.ai.CodexModel)
	default:
		m.showModelItems(msg.models, m.bedrockModel)
	}
	return nil
}

func (m *Model) showModelItems(models []bedrock.ModelInfo, current string) {
	items := make([]list.Item, len(models))
	selected := 0
	for i, model := range models {
		items[i] = modelItem{model: model}
		if model.ID == current {
			selected = i
		}
	}
	m.setModelItems(m.pickingProvider.Title()+" · search models by name or ID · Enter to select", items, selected)
}
