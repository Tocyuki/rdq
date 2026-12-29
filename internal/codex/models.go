package codex

import (
	"context"
	"errors"
	"os"

	"github.com/Tocyuki/rdq/internal/agentcli"
	"github.com/Tocyuki/rdq/internal/bedrock"
)

func (Client) ListModels(ctx context.Context) ([]bedrock.ModelInfo, error) {
	env := environment()
	if err := checkLogin(ctx, os.TempDir(), env); err != nil {
		return nil, err
	}
	var models []bedrock.ModelInfo
	err := agentcli.Run(ctx, "codex", []string{"app-server", "--stdio", "--forced-login-method", "chatgpt"}, env, func(r *agentcli.RPC) error {
		init := map[string]any{"id": "init", "method": "initialize", "params": map[string]any{"clientInfo": map[string]string{"name": "rdq", "version": "1.0.0"}}}
		if err := r.Call("init", init, &struct{}{}); err != nil {
			return err
		}
		if err := r.Send(map[string]string{"method": "initialized"}); err != nil {
			return err
		}
		cursor := ""
		for {
			params := map[string]any{"includeHidden": false}
			if cursor != "" {
				params["cursor"] = cursor
			}
			var page struct {
				Data []struct {
					Model, DisplayName, Description string
					Hidden, IsDefault               bool
				}
				NextCursor string
			}
			if err := r.Call("models", map[string]any{"id": "models", "method": "model/list", "params": params}, &page); err != nil {
				return err
			}
			for _, m := range page.Data {
				if m.Hidden || m.Model == "" {
					continue
				}
				if m.DisplayName == "" {
					m.DisplayName = m.Model
				}
				item := bedrock.ModelInfo{ID: m.Model, Name: m.DisplayName, Description: m.Description}
				if m.IsDefault {
					models = append([]bedrock.ModelInfo{item}, models...)
				} else {
					models = append(models, item)
				}
			}
			if page.NextCursor == "" {
				return nil
			}
			if page.NextCursor == cursor {
				return errors.New("repeated model cursor")
			}
			cursor = page.NextCursor
		}
	})
	return models, err
}
