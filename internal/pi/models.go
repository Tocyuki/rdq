package pi

import (
	"context"

	"github.com/Tocyuki/rdq/internal/agentcli"
	"github.com/Tocyuki/rdq/internal/bedrock"
)

func (Client) ListModels(ctx context.Context) ([]bedrock.ModelInfo, error) {
	type model struct{ Provider, ID, Name string }
	var state struct{ Model model }
	var available struct{ Models []model }
	err := agentcli.Run(ctx, "pi", append([]string{"--mode", "rpc"}, baseArgs...), environment(), func(r *agentcli.RPC) error {
		if err := r.Call("state", map[string]string{"id": "state", "type": "get_state"}, &state); err != nil {
			return err
		}
		return r.Call("models", map[string]string{"id": "models", "type": "get_available_models"}, &available)
	})
	if err != nil {
		return nil, err
	}
	var models []bedrock.ModelInfo
	for _, m := range available.Models {
		if m.Provider == "" || m.ID == "" {
			continue
		}
		if m.Name == "" {
			m.Name = m.ID
		}
		item := bedrock.ModelInfo{ID: m.Provider + "/" + m.ID, Name: m.Name}
		if state.Model.Provider == m.Provider && state.Model.ID == m.ID {
			models = append([]bedrock.ModelInfo{item}, models...)
		} else {
			models = append(models, item)
		}
	}
	return models, nil
}
