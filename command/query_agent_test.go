package command

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestAgentQueryGuards(t *testing.T) {
	setupHistoryEnv(t)
	for _, tc := range []struct {
		sql, output string
		readonly    bool
		limit, exit int
		code        string
	}{
		{"", "table", true, 0, exitUsage, "INVALID_ARGUMENT"},
		{"SELECT 1", "csv", true, 0, exitUsage, "INVALID_ARGUMENT"},
		{"SELECT 1", "jsonl", true, 0, exitUsage, "INVALID_ARGUMENT"},
		{"SELECT 1", "json", true, 1, exitUsage, "INVALID_ARGUMENT"},
		{"DELETE FROM t", "table", true, 0, exitReadOnly, "READ_ONLY"},
		{"DELETE FROM t", "table", false, 0, exitNotConfirmed, "CONFIRMATION_REQUIRED"},
	} {
		g := defaultGlobals()
		g.Agent, g.Limit = true, tc.limit
		c := &ExecCmd{SQL: tc.sql, Output: tc.output, loadState: readOnlyState(&tc.readonly),
			isTerminal: func(io.Reader) bool { t.Fatal("unexpected prompt"); return true },
			executeSQL: fakeExecute(nil, errors.New("unexpected request"), 0)}
		var out, errOut bytes.Buffer
		code := runExec(c, g, strings.NewReader("yes\n"), &out, &errOut)
		if code != tc.exit || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.code) || errOut.Len() != 0 {
			t.Errorf("%+v: exit=%d stdout=%q stderr=%q", tc, code, out.String(), errOut.String())
		}
	}
}

func TestNonInteractiveDestructiveStatement(t *testing.T) {
	setupHistoryEnv(t)
	g := defaultGlobals()
	g.NonInteractive = true
	readonly := false
	c := &ExecCmd{SQL: "DELETE FROM t", loadState: readOnlyState(&readonly), isTerminal: func(io.Reader) bool { return true }, executeSQL: fakeExecute(nil, errors.New("unexpected request"), 0)}
	stdin := strings.NewReader("yes\n")
	if code := runExec(c, g, stdin, io.Discard, io.Discard); code != exitNotConfirmed || stdin.Len() != 4 {
		t.Errorf("exit %d, remaining input %d", code, stdin.Len())
	}
}

func TestAgentAskOutput(t *testing.T) {
	setupHistoryEnv(t)
	const sql = "SELECT id FROM t ORDER BY id"
	for _, tc := range []struct {
		dry    bool
		askErr error
		want   string
		exit   int
	}{
		{true, nil, sql, exitSuccess},
		{false, nil, sql, exitSuccess},
		{false, context.DeadlineExceeded, "TIMEOUT", exitTimeout},
		{false, errors.New("unavailable"), "GENERATION_FAILED", exitError},
	} {
		g := askGlobals()
		g.Agent = true
		if !tc.dry {
			g.Limit, g.Offset = 1, 8
		}
		c := &AskCmd{Prompt: []string{"users"}, DryRun: tc.dry, askBedrock: fakeAsk(sql, tc.askErr), loadState: readOnlyState(nil), loadSchema: nilSchema(), loadAictx: fakeAictx("")}
		c.executeSQL = func(_ context.Context, _ aws.Config, _ runner.Target, query string) (*runner.Result, time.Duration, error) {
			if tc.dry || !strings.Contains(query, "LIMIT 2 OFFSET 8") {
				t.Fatalf("unexpected SQL %s", query)
			}
			return &runner.Result{Columns: []string{"id"}, Rows: [][]any{{"first"}, {"lookahead"}}, Updated: -1}, 0, nil
		}
		var out, errOut bytes.Buffer
		code := runAsk(c, g, strings.NewReader(""), &out, &errOut)
		if code != tc.exit || !json.Valid(out.Bytes()) || !strings.Contains(out.String(), tc.want) || errOut.Len() != 0 || strings.Contains(out.String(), "lookahead") {
			t.Errorf("%+v: exit=%d stdout=%q stderr=%q", tc, code, out.String(), errOut.String())
		}
	}
}

func TestQueryOutputModes(t *testing.T) {
	setupHistoryEnv(t)
	for _, tc := range []struct {
		output  string
		compact bool
		size    int
		want    string
	}{
		{"json", true, 0, "[{\"id\":1}]"},
		{"jsonl", false, 0, "{\"id\":1}"},
		{"jsonl", false, 2, "{\"id\":1}"},
	} {
		g := defaultGlobals()
		g.Compact = tc.compact
		res := &runner.Result{Columns: []string{"id"}, Rows: [][]any{{1}}, Updated: -1}
		c := &ExecCmd{SQL: "SELECT id FROM t ORDER BY id", Output: tc.output, PageSize: tc.size, executeSQL: fakeExecute(res, nil, 0), loadState: readOnlyState(nil)}
		var out, errOut bytes.Buffer
		if code := runExec(c, g, strings.NewReader(""), &out, &errOut); code != exitSuccess || strings.TrimSpace(out.String()) != tc.want {
			t.Errorf("%+v: exit=%d stdout=%q stderr=%q", tc, code, out.String(), errOut.String())
		}
	}
}
