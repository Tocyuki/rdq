// Package agentcli handles short-lived stdio sessions for model discovery.
package agentcli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

type RPC struct {
	in  *json.Encoder
	out *json.Decoder
}

// Run starts a private server for a single picker. Never log payloads:
// provider metadata may include credentials.
func Run(ctx context.Context, name string, args, env []string, fn func(*RPC) error) error {
	dir, err := os.MkdirTemp("", "rdq-models-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	defer stdin.Close()
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	defer stdout.Close()
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	err = fn(&RPC{json.NewEncoder(stdin), json.NewDecoder(stdout)})
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("%s model discovery: %w", name, err)
	}
	return nil
}

func (r *RPC) Send(msg any) error { return r.in.Encode(msg) }

// Ignore asynchronous notifications while waiting for the matching ID.
func (r *RPC) Call(id string, msg, reply any) error {
	if err := r.Send(msg); err != nil {
		return err
	}
	for {
		var response struct {
			ID           json.RawMessage
			Error        json.RawMessage
			Success      *bool
			Result, Data json.RawMessage
		}
		if err := r.out.Decode(&response); err != nil {
			return errors.New("no valid RPC response; check CLI version and authentication")
		}
		var received string
		if json.Unmarshal(response.ID, &received) != nil || received != id {
			continue
		}
		if (response.Success != nil && !*response.Success) || (len(response.Error) > 0 && string(response.Error) != "null") {
			return errors.New("request rejected; check CLI version and authentication")
		}
		payload := response.Result
		if payload == nil {
			payload = response.Data
		}
		if json.Unmarshal(payload, reply) != nil {
			return errors.New("invalid model response")
		}
		return nil
	}
}
