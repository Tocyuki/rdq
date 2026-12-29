// Package codex uses the local Codex CLI's ChatGPT session. Credentials
// and token refresh stay entirely within Codex.
package codex

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Tocyuki/rdq/internal/bedrock"
)

type Client struct{}

func (c Client) Ask(ctx context.Context, model, system string, messages []bedrock.Message) (string, error) {
	reply, err := c.Explain(ctx, model, system, messages)
	if err != nil {
		return "", err
	}
	return bedrock.StripCodeFence(reply), nil
}

// Require a complete JSON reply so progress events, diagnostics and partial
// output from an interrupted process can never become executable SQL.
const replySchema = `{"type":"object","properties":{"reply":{"type":"string"}},"required":["reply"],"additionalProperties":false}`

func (Client) Explain(ctx context.Context, model, system string, messages []bedrock.Message) (string, error) {
	dir, err := os.MkdirTemp("", "rdq-codex-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	env := environment()
	if err := checkLogin(ctx, dir, env); err != nil {
		return "", err
	}
	schema := filepath.Join(dir, "schema.json")
	output := filepath.Join(dir, "answer.json")
	if err := os.WriteFile(schema, []byte(replySchema), 0600); err != nil {
		return "", err
	}

	var input bytes.Buffer
	input.WriteString("Answer the last user turn using the instructions and conversation below. Do not use tools or execute SQL. Put the entire answer in the reply field.\n")
	if err := json.NewEncoder(&input).Encode(struct {
		Instructions string
		Conversation []bedrock.Message
	}{system, messages}); err != nil {
		return "", err
	}

	args := []string{"exec", "--ignore-user-config", "--ephemeral", "--skip-git-repo-check",
		"--sandbox", "read-only", "--disable", "shell_tool", "--disable", "apps", "--disable", "plugins",
		"--no-subagents", "--no-read-memories", "--web-search", "disabled",
		"--output-schema", schema, "--output-last-message", output}
	if model != "" {
		args = append(args, "--model="+model)
	}
	cmd := exec.CommandContext(ctx, "codex", append(args, "-")...)
	cmd.Dir = dir
	cmd.Stdin = &input
	cmd.Env = env
	// Codex can echo the entire prompt to stderr. Never include it in errors.
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", fmt.Errorf("codex: %w", ctx.Err())
		}
		return "", fmt.Errorf("codex exec failed (%w); check codex login status (ChatGPT), CLI version, model and usage limits", err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		return "", fmt.Errorf("read codex reply: %w", err)
	}
	var result struct{ Reply string }
	if json.Unmarshal(data, &result) != nil || strings.TrimSpace(result.Reply) == "" {
		return "", errors.New("codex returned an invalid or empty reply")
	}
	return result.Reply, nil
}

func environment() []string {
	env := []string{}
	// Only forward environment needed for the CLI, networking and login.
	for _, key := range []string{"HOME", "USER", "PATH", "CODEX_HOME", "TMPDIR", "TEMP", "TMP", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "SystemRoot", "LANG", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "SSL_CERT_FILE", "SSL_CERT_DIR"} {
		if v, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+v)
		}
	}

	return env
}

func checkLogin(ctx context.Context, dir string, env []string) error {
	// Check before passing any database context. Never change the user's
	// login mode or silently use a stored API key.
	status := exec.CommandContext(ctx, "codex", "login", "status")
	status.Dir, status.Env = dir, env
	info, err := status.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, exec.ErrNotFound) {
		return errors.New("codex CLI not found on PATH; install Codex CLI and run codex login")
	}
	if err != nil || !bytes.Contains(info, []byte("Logged in using ChatGPT")) {
		return errors.New("Codex requires a ChatGPT session; run codex login and choose ChatGPT")
	}

	return nil
}
