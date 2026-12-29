// Package pi uses Pi's configured models and authentication in print mode.
package pi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/Tocyuki/rdq/internal/bedrock"
)

type Client struct{}

func (c Client) Ask(ctx context.Context, model, system string, messages []bedrock.Message) (string, error) {
	text, err := c.Explain(ctx, model, system, messages)
	if err != nil {
		return "", err
	}
	return bedrock.StripCodeFence(text), nil
}

func (Client) Explain(ctx context.Context, model, system string, messages []bedrock.Message) (string, error) {
	dir, err := os.MkdirTemp("", "rdq-pi-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	// Keep user-level provider extensions (including custom model routers).
	// Do not put SQL, schema, or conversation history in process arguments.
	args := []string{"--print", "--mode", "json"}
	args = append(args, baseArgs...)
	args = append(args, "--system-prompt", "Follow the instructions in the input JSON. Answer the last user turn using the supplied conversation. Never execute SQL or use tools.")
	if model != "" {
		if strings.HasPrefix(model, "-") {
			return "", errors.New("invalid Pi model")
		}
		args = append(args, "--model", model)
	}
	var input bytes.Buffer
	if err := json.NewEncoder(&input).Encode(struct {
		Instructions string
		Conversation []bedrock.Message
	}{system, messages}); err != nil {
		return "", err
	}

	cmd := exec.CommandContext(ctx, "pi", args...)
	cmd.Dir = dir
	cmd.Stdin = &input
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = environment()
	// Bound the lifetime of the stdout pipe even for extension subprocesses.
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	done := make(chan error, 1)
	go func() { err := cmd.Run(); writer.Close(); done <- err }()
	reply, parseErr := readReply(reader)
	reader.Close()
	err = <-done
	if ctx.Err() != nil {
		return "", fmt.Errorf("pi: %w", ctx.Err())
	}
	if errors.Is(err, exec.ErrNotFound) {
		return "", errors.New("Pi CLI not found on PATH; install and configure Pi")
	}
	if err != nil {
		return "", fmt.Errorf("pi failed (%w); check Pi login, model and CLI version", err)
	}
	return reply, parseErr
}

// Only a completed assistant turn may supply SQL. Pi also emits user
// prompts, thinking, progress, retries and partial text on stdout.
func readReply(r io.Reader) (string, error) {
	dec := json.NewDecoder(r)
	var reply string
	var settled bool
	for {
		var event struct {
			Type    string
			Aborted bool
			Message struct {
				Role, StopReason string
				Content          json.RawMessage
			}
		}
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("invalid Pi JSON stream")
		}
		switch event.Type {
		case "agent_start", "turn_start":
			reply = ""
			settled = false
		case "message_end":
			if event.Message.Role != "assistant" {
				continue
			}
			reply = ""
			if event.Message.StopReason != "stop" {
				continue
			}
			var blocks []struct{ Type, Text string }
			if json.Unmarshal(event.Message.Content, &blocks) != nil {
				return "", errors.New("invalid Pi assistant content")
			}
			for _, block := range blocks {
				if block.Type == "text" {
					reply += block.Text
				}
			}
		case "agent_settled":
			settled = !event.Aborted
		}
	}
	if !settled || strings.TrimSpace(reply) == "" {
		return "", errors.New("Pi returned an incomplete or empty response")
	}
	return reply, nil
}

func environment() []string {
	// Allow provider credentials configured via environment variables, but
	// keep rdq configuration and AWS connection credentials out of Pi.
	env := []string{}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !strings.HasPrefix(strings.ToUpper(key), "AWS_") && !strings.HasPrefix(strings.ToUpper(key), "RDQ_") {
			env = append(env, kv)
		}
	}
	return env
}

var baseArgs = []string{"--no-session", "--no-tools", "--no-mcp",
	"--no-skills", "--no-context-files", "--no-prompt-templates", "--no-approve", "--offline",
}
