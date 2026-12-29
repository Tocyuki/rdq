//go:build !windows

package codex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tocyuki/rdq/internal/bedrock"
)

func fakeCLI(t *testing.T, status, body string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\nset -eu\nif [ \"$1\" = login ]; then echo '" + status + "' >&2; exit 0; fi\n" + body
	if err := os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

const loggedIn = "Logged in using ChatGPT"

func TestConversation(t *testing.T) {
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret")
	t.Setenv("OPENAI_API_KEY", "secret")
	fakeCLI(t, loggedIn, `
test -z "${AWS_SECRET_ACCESS_KEY-}${OPENAI_API_KEY-}"
case "$*" in *private*) exit 1;; esac
test "$1" = exec
while [ "$#" -gt 0 ]; do
 case "$1" in
 --output-last-message) out=$2;;
 --model=test-model) model=yes;;
 esac
 shift
done
test "$model" = yes
grep -q 'instructions.*private.*assistant.*SELECT 1.*followup'
echo "progress"
printf '%s' '{"reply":"\u0060\u0060\u0060sql\nSELECT 2\n\u0060\u0060\u0060"}' > "$out"`)
	messages := []bedrock.Message{{Role: bedrock.RoleUser, Text: "private"}, {Role: bedrock.RoleAssistant, Text: "SELECT 1"}, {Role: bedrock.RoleUser, Text: "followup"}}
	c := Client{}
	sql, err := c.Ask(t.Context(), "test-model", "instructions", messages)
	if err != nil || sql != "SELECT 2" {
		t.Fatalf("%q %v", sql, err)
	}
	prose, err := c.Explain(t.Context(), "test-model", "instructions", messages)
	if err != nil || !strings.HasPrefix(prose, "\x60\x60\x60sql") {
		t.Fatalf("%q %v", prose, err)
	}
}

func TestFailures(t *testing.T) {
	for _, tc := range []struct{ status, body, want string }{
		{"Logged in using an API key", "exit 1", "codex login and choose ChatGPT"},
		{loggedIn, "echo private >&2; exit 1", "exec failed"},
		{loggedIn, `while [ "$1" != --output-last-message ]; do shift; done; echo 'SELECT 1' > "$2"`, "invalid or empty"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			fakeCLI(t, tc.status, tc.body)
			sql, err := Client{}.Ask(t.Context(), "", "private", nil)
			if sql != "" || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("%q %v", sql, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Client{}).Ask(ctx, "", "", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestModelDiscovery(t *testing.T) {
	fakeCLI(t, loggedIn, `
read -r init
echo '{"id":"init","result":{}}'
read -r ready
read -r list
echo '{"method":"notification"}'
echo '{"id":"models","result":{"data":[{"model":"hidden","hidden":true},{"model":"other"}],"nextCursor":"page2"}}'
read -r next
case "$next" in *page2*) echo '{"id":"models","result":{"data":[{"model":"default","isDefault":true}]}}';; esac`)
	models, err := (Client{}).ListModels(t.Context())
	if err != nil || len(models) != 2 || models[0].ID != "default" || models[1].ID != "other" {
		t.Fatalf("%v %v", models, err)
	}
}
