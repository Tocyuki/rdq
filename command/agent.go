package command

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
)

func agentJSON(w io.Writer, v any) int {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return exitError
	}
	return exitSuccess
}

// AgentFailure writes the same error envelope for startup and command failures.
func AgentFailure(w io.Writer, exit int, code, message, hint string) int {
	if agentJSON(w, map[string]any{"ok": false, "error": map[string]any{
		"code": code, "message": message, "hint": hint, "retryable": false,
	}}) != exitSuccess {
		return exitError
	}
	return exit
}

func agentExecutionError(w io.Writer, err error) int {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return AgentFailure(w, exitTimeout, "TIMEOUT", err.Error(), "Check whether the statement completed before retrying.")
	case errors.Is(err, runner.ErrEmptySQL), errors.Is(err, runner.ErrInvalidPage):
		return AgentFailure(w, exitUsage, "INVALID_ARGUMENT", err.Error(), "Check the SQL and paging options.")
	case runner.IsResponseTooLarge(err):
		return AgentFailure(w, exitError, "RESULT_TOO_LARGE", err.Error(), "For a repeatable SELECT, use a unique ORDER BY with --limit. Reduce the selected columns if one row is too large.")
	default:
		return AgentFailure(w, exitError, "EXECUTION_FAILED", err.Error(), "Check the target, permissions and SQL.")
	}
}

type agentResponse struct {
	OK         bool     `json:"ok"`
	Columns    []string `json:"columns"`
	Rows       [][]any  `json:"rows"`
	RowCount   int      `json:"row_count"`
	Updated    int64    `json:"updated"`
	ElapsedMS  int64    `json:"elapsed_ms"`
	HasMore    bool     `json:"has_more"`
	NextOffset *int     `json:"next_offset,omitempty"`
	SQL        string   `json:"sql,omitempty"`
}

func agentResult(w io.Writer, g *Globals, res *runner.Result, elapsed time.Duration, generatedSQL string) int {
	if res == nil {
		return AgentFailure(w, exitError, "EXECUTION_FAILED", "No result returned.", "Check the statement outcome.")
	}
	rows := res.Rows
	if rows == nil {
		rows = [][]any{}
	}
	columns := res.Columns
	if columns == nil {
		columns = []string{}
	}
	count := len(rows)
	for _, limit := range []int{g.Limit, g.MaxRows} {
		if limit > 0 {
			count = min(count, limit)
		}
	}
	encode := func(n int) ([]byte, error) {
		out := agentResponse{OK: true, Columns: columns, Rows: rows[:n], RowCount: n, Updated: res.Updated, ElapsedMS: elapsed.Milliseconds(), HasMore: n < len(rows), SQL: generatedSQL}
		if out.HasMore && g.Limit > 0 {
			next := g.Offset + n
			out.NextOffset = &next
		}
		return json.Marshal(out)
	}
	data, err := encode(count)
	if err == nil && g.MaxBytes > 0 && len(data)+1 > g.MaxBytes {
		// All candidate prefixes here omit at least one row and have the same metadata fields.
		count = sort.Search(count, func(i int) bool {
			b, e := encode(i)
			return e != nil || len(b)+1 > g.MaxBytes
		}) - 1
		if count < 1 {
			return AgentFailure(w, exitError, "OUTPUT_LIMIT", "Result metadata or the first row exceeds --max-bytes.", "Increase --max-bytes or select fewer columns. The statement already ran.")
		}
		data, err = encode(count)
	}
	if err != nil {
		return AgentFailure(w, exitError, "ENCODING_FAILED", err.Error(), "Check the returned column types.")
	}
	if _, err = w.Write(append(data, '\n')); err != nil {
		return exitError
	}
	return exitSuccess
}

type CheckCmd struct {
	SQL  string `arg:"" optional:"" help:"SQL to classify locally without execution."`
	File string `short:"f" help:"SQL file, or - for stdin."`
	JSON bool   `name:"json" help:"Emit compact JSON (default)."`
}

func (c *CheckCmd) Run(g *Globals) error {
	if c.File == stdinSentinel && defaultIsTerminal(os.Stdin) {
		os.Exit(AgentFailure(os.Stdout, exitUsage, "INVALID_ARGUMENT", "Pipe SQL into --file - or pass a file path.", ""))
	}
	sql, err := (&ExecCmd{SQL: c.SQL, File: c.File}).resolveSQLInput(os.Stdin)
	if err == nil && strings.TrimSpace(sql) == "" {
		err = runner.ErrEmptySQL
	}
	if err != nil {
		os.Exit(AgentFailure(os.Stdout, exitUsage, "INVALID_ARGUMENT", err.Error(), "Pass SQL or --file."))
	}
	read := runner.IsReadOnlySQL(sql)
	need, reason := runner.NeedsConfirmation(sql)
	os.Exit(agentJSON(os.Stdout, map[string]any{"ok": true, "read_only": read, "blocked": g.ReadOnly && !read, "requires_confirmation": need, "reason": reason}))
	return nil
}

type StatusCmd struct {
	JSON bool `name:"json" help:"Emit compact JSON (default)."`
}

func (c *StatusCmd) Run(g *Globals) error {
	os.Exit(agentJSON(os.Stdout, map[string]any{"ok": true, "profile": g.Profile, "cluster": g.ClusterArn, "database": g.Database, "read_only": g.ReadOnly, "production": g.Production, "configured": len(g.Missing) == 0, "missing": g.Missing}))
	return nil
}
