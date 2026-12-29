// Package ai shares CLI provider selection between rdq ask and the TUI.
package ai

import (
	"context"

	"github.com/Tocyuki/rdq/internal/bedrock"
	"github.com/Tocyuki/rdq/internal/codex"
	"github.com/Tocyuki/rdq/internal/pi"
)

type Client interface {
	ListModels(context.Context) ([]bedrock.ModelInfo, error)
	Ask(context.Context, string, string, []bedrock.Message) (string, error)
	Explain(context.Context, string, string, []bedrock.Message) (string, error)
}

const (
	Bedrock = "bedrock"
	Codex   = "codex"
	Pi      = "pi"
)

type Config struct {
	Provider   string
	CodexModel string
	PiModel    string
}

// External returns nil for the default, AWS-backed Bedrock path.
func (c Config) External() (Client, string) {
	switch c.Provider {
	case Codex:
		return codex.Client{}, c.CodexModel
	case Pi:
		return pi.Client{}, c.PiModel
	default:
		return nil, ""
	}
}
