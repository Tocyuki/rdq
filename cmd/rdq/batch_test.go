package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBatchCLI(t *testing.T) {
	if os.Getenv("RDQ_TEST_CHILD") == "1" {
		os.Args = append([]string{"rdq"}, os.Args[3:]...)
		main()
		return
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	state := []byte(`{"profiles":{"demo":{"cluster":"cluster-a","secret":"do-not-print","database":"db","is_production":true,"is_read_only":true}}}`)
	if err := os.WriteFile(path, state, 0600); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args []string
		exit int
		want []string
	}{
		{[]string{"status", "--json", "-p", "demo"}, 0, []string{`"configured":true`, `"production":true`, `"read_only":true`}},
		{[]string{"--agent", "status", "-p", "demo", "--cluster", "other"}, 0, []string{`"configured":false`, `"--secret"`, `"--database"`}},
		{[]string{"check", "--agent", "-f", "-"}, 0, []string{`"requires_confirmation":true`, `"blocked":true`}},
		{[]string{"exec", "--agent", "SELECT 1"}, 2, []string{"CONNECTION_REQUIRED"}},
		{[]string{"--agent", "exec", "--badflag"}, 2, []string{"INVALID_ARGUMENT"}},
		{[]string{"exec", "--agent", "--offset", "2", "SELECT 1"}, 2, []string{"INVALID_ARGUMENT"}},
		{[]string{"exec", "--agent", "--profile", "SELECT 1", "--secret"}, 2, []string{"INVALID_ARGUMENT"}},
		{[]string{"--agent", "tui"}, 2, []string{"INVALID_ARGUMENT"}},
		{[]string{"--agent", "exec", "--cluster", "a", "--secret", "s", "--database", "d", "SELECT 1"}, 1, []string{"CREDENTIALS_REQUIRED"}},
	}
	for _, tc := range tests {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], append([]string{"-test.run=^TestBatchCLI$", "--"}, tc.args...)...)
			cmd.Env = []string{"RDQ_TEST_CHILD=1", "RDQ_STATE_FILE=" + path, "HOME=" + dir, "AWS_EC2_METADATA_DISABLED=true", "AWS_REGION=us-east-1", "AWS_CONFIG_FILE=" + filepath.Join(dir, "config"), "AWS_SHARED_CREDENTIALS_FILE=" + filepath.Join(dir, "credentials")}
			cmd.Stdin = strings.NewReader("DELETE FROM test")
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || !json.Valid(out) || bytes.Contains(out, []byte("do-not-print")) {
				t.Fatalf("err=%v stdout=%s stderr=%s", err, out, stderr.String())
			}
			for _, want := range tc.want {
				if !bytes.Contains(out, []byte(want)) {
					t.Errorf("missing %s in %s", want, out)
				}
			}
		})
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, state) {
		t.Fatalf("state changed: %v", err)
	}
}
