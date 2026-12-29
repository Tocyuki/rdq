package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/Tocyuki/rdq/internal/state"
	"github.com/aws/aws-sdk-go-v2/aws"
)

// sqlPipeline is the downstream half shared by `rdq exec` and `rdq ask`:
// read-only gate → destructive confirmation → Data API → history → render.
// Keeping one implementation guarantees both commands apply identical
// policies and exit codes (and match the gates the TUI applies).
type sqlPipeline struct {
	name         string // stderr prefix, e.g. "rdq exec"
	yes          bool   // --yes: skip destructive confirmation
	output       string // --output format
	pageSize     int
	generatedSQL string

	executeSQL func(ctx context.Context, cfg aws.Config, target runner.Target, sql string) (*runner.Result, time.Duration, error)
	loadState  func() (*state.State, error)
	isTerminal func(io.Reader) bool
}

func ValidateQueryOptions(g *Globals, output string, pageSize int) error {
	switch {
	case g.Agent && (output == "csv" || output == "jsonl" || pageSize != 0):
		return errors.New("--agent cannot be combined with CSV, JSONL or --page-size")
	case g.Compact && (g.Agent || output != "json"):
		return errors.New("--compact requires -o json without --agent")
	case pageSize < 0 || (pageSize > 0 && output != "csv" && output != "jsonl"):
		return errors.New("--page-size must be nonnegative and paging requires -o csv or -o jsonl")
	}
	return nil
}

// run executes sql and returns the process exit code. sql must already be
// non-empty; input validation is the caller's job.
func (p sqlPipeline) run(globals *Globals, sql string, stdin io.Reader, stdout, stderr io.Writer) int {
	errorf := func(msg string) { fmt.Fprintln(stderr, p.name+": "+msg) }

	if isReadOnlyProfile(p.loadState, globals.Profile) && !runner.IsReadOnlySQL(sql) {
		recordHistory(p.name, globals, sql, runner.ErrWriteBlocked, 0)
		if globals.Agent {
			return AgentFailure(stdout, exitReadOnly, "READ_ONLY", runner.ErrWriteBlocked.Error(), "Use a read-only query.")
		}
		errorf(runner.ErrWriteBlocked.Error())
		errorf("disable read-only mode in the TUI (F8), then retry.")
		return exitReadOnly
	}

	if need, reason := runner.NeedsConfirmation(sql); need && !p.yes {
		if globals.Agent {
			return AgentFailure(stdout, exitNotConfirmed, "CONFIRMATION_REQUIRED", reason, "Review the SQL before passing --yes.")
		}
		if globals.NonInteractive || !p.isTerminal(stdin) {
			errorf("destructive statement requires --yes in non-interactive mode.")
			errorf(reason)
			return exitNotConfirmed
		}
		if !promptConfirm(p.name, stdin, stderr, reason) {
			errorf("aborted by user.")
			return exitNotConfirmed
		}
	}

	target := runner.Target{
		Profile:  globals.Profile,
		Region:   globals.AWSConfig.Region,
		Cluster:  globals.ClusterArn,
		Secret:   globals.SecretArn,
		Database: globals.Database,
	}
	execute := func(ctx context.Context, query string) (*runner.Result, time.Duration, error) {
		ctx, cancel := context.WithTimeout(ctx, runner.ExecuteTimeout)
		defer cancel()
		return p.executeSQL(ctx, globals.AWSConfig, target, query)
	}
	var res *runner.Result
	var elapsed time.Duration
	var execErr error
	if globals.Agent && globals.Limit > 0 {
		start := time.Now()
		size := globals.Limit
		if globals.MaxRows > 0 {
			size = min(size, globals.MaxRows)
		}
		ctx, cancel := context.WithTimeout(context.Background(), runner.ExecuteTimeout)
		defer cancel()
		res, execErr = runner.ReadPage(ctx, execute, sql, globals.Offset, size+1)
		elapsed = time.Since(start)
	} else if p.pageSize > 0 {
		start := time.Now()
		stream := runner.StreamCSV
		if p.output == "jsonl" {
			stream = runner.StreamJSONL
		}
		execErr = stream(context.Background(), execute, sql, p.pageSize, stdout)
		elapsed = time.Since(start)
		if execErr != nil {
			execErr = fmt.Errorf("%s output may be incomplete: %w", strings.ToUpper(p.output), execErr)
		}
	} else {
		res, elapsed, execErr = execute(context.Background(), sql)
	}
	recordHistory(p.name, globals, sql, execErr, elapsed)

	if globals.Agent {
		if execErr != nil {
			return agentExecutionError(stdout, execErr)
		}
		return agentResult(stdout, globals, res, elapsed, p.generatedSQL)
	}
	if execErr != nil {
		errorf(execErr.Error())
		if p.pageSize == 0 && runner.IsResponseTooLarge(execErr) {
			errorf("For a SELECT, use a unique ORDER BY and export with rdq exec --page-size 100 -o csv.")
		}
		switch {
		case errors.Is(execErr, context.DeadlineExceeded):
			return exitTimeout
		case errors.Is(execErr, runner.ErrEmptySQL):
			return exitUsage
		default:
			return exitError
		}
	}

	if p.pageSize > 0 {
		return exitSuccess
	}
	if err := renderResult(stdout, stderr, res, p.output, globals.Compact); err != nil {
		errorf(err.Error())
		return exitError
	}
	return exitSuccess
}
