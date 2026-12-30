package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Tocyuki/rdq/internal/aictx"
	"github.com/Tocyuki/rdq/internal/bedrock"
	"github.com/Tocyuki/rdq/internal/runner"
	"github.com/Tocyuki/rdq/internal/schema"
	"github.com/Tocyuki/rdq/internal/state"
	"github.com/aws/aws-sdk-go-v2/aws"
)

// aiTimeout caps how long a single AI call is allowed to run.
// Mirrors internal/tui/ai.go askCmd so TUI and CLI agree on the wait.
const aiTimeout = 90 * time.Second

// AskCmd is the Kong struct for `rdq ask`. It turns a natural-language
// prompt into SQL via the selected provider and then funnels the generated
// statement through the same downstream pipeline exec uses (read-only
// gate → destructive confirmation → Data API → history → render), so a
// user who flips read-only on in the TUI sees identical behaviour here.
//
// The unexported seams exist so ask_test.go can exercise every branch
// without hitting AWS. Production callers should never set them.
type AskCmd struct {
	Prompt []string `arg:"" help:"Natural-language prompt. Multiple tokens are joined with spaces so quoting is optional."`
	Output string   `short:"o" default:"table" enum:"table,json,csv,jsonl" help:"Output format: table, json, csv, or jsonl."`
	DryRun bool     `short:"n" help:"Print the generated SQL to stdout and exit without executing. Handy for piping into 'rdq exec --file -'."`
	Quiet  bool     `short:"q" help:"Suppress the '-- Generated SQL:' echo on stderr. Error messages and '(N rows affected)' still go to stderr."`
	Yes    bool     `short:"y" help:"Skip confirmation for destructive statements (DELETE/UPDATE without WHERE, TRUNCATE). Required in non-interactive shells for those statements."`

	askBedrock func(ctx context.Context, cfg aws.Config, modelID, systemPrompt, userPrompt string) (string, error)
	loadSchema func(cluster, database string) (*schema.Snapshot, error)
	loadAictx  func(cluster, database string) (string, error)
	executeSQL func(ctx context.Context, cfg aws.Config, target runner.Target, sql string) (*runner.Result, time.Duration, error)
	loadState  func() (*state.State, error)
	isTerminal func(io.Reader) bool
}

// Run is the Kong entrypoint. It delegates to runAsk for all real logic so
// tests can drive the pure function directly and observe exit codes without
// terminating the test binary via os.Exit.
func (c *AskCmd) Run(globals *Globals) error {
	os.Exit(runAsk(c, globals, os.Stdin, os.Stdout, os.Stderr))
	return nil
}

// runAsk is the testable core of `rdq ask`. The pipeline:
//
//  1. Validate prompt and Bedrock model.
//  2. Load the cached schema snapshot (if present); cache-miss is OK.
//  3. Build the SQL-assistant system prompt and call the selected provider.
//  4. Detect the "all comments" fallback the system prompt uses when the
//     model cannot generate runnable SQL — executing that would look like
//     a silent success. Surface it as a user error instead.
//  5. Echo the generated SQL to stderr (so stdout stays a clean data stream).
//  6. Dry-run stops here; otherwise hand off to the same read-only +
//     destructive-confirmation + execute + history + render pipeline
//     exec uses.
func runAsk(c *AskCmd, globals *Globals, stdin io.Reader, stdout, stderr io.Writer) int {
	c.setDefaultSeams()

	if err := ValidateQueryOptions(globals, c.Output, 0); err != nil {
		if globals.Agent {
			return AgentFailure(stdout, exitUsage, "INVALID_ARGUMENT", err.Error(), "")
		}
		fmt.Fprintln(stderr, "rdq ask: "+err.Error())
		return exitUsage
	}

	prompt := strings.TrimSpace(strings.Join(c.Prompt, " "))
	if prompt == "" {
		if globals.Agent {
			return AgentFailure(stdout, exitUsage, "INVALID_ARGUMENT", "Provide a natural-language prompt.", "")
		}
		fmt.Fprintln(stderr, "rdq ask: provide a natural-language prompt as the positional argument.")
		return exitUsage
	}
	external, model := globals.AI.External()
	if external == nil && strings.TrimSpace(globals.BedrockModel) == "" {
		if globals.Agent {
			return AgentFailure(stdout, exitUsage, "MODEL_REQUIRED", "No Bedrock model configured.", "Pass --bedrock-model <id>.")
		}
		fmt.Fprintln(stderr, "rdq ask: no Bedrock model configured.")
		fmt.Fprintln(stderr, "rdq ask: run `rdq tui` once to pick a model (it is cached per profile), or pass --bedrock-model <id>.")
		return exitUsage
	}

	// Cached snapshot only — ask CLI never blocks on a live
	// information_schema fetch. The prompt template already handles a
	// nil snapshot by omitting the schema block, and on a miss the
	// model will most likely hit the "Cannot generate SQL" path which
	// we surface as an error below.
	var snapshot *schema.Snapshot
	var userContext string
	if globals.ClusterArn != "" && globals.Database != "" {
		if snap, err := c.loadSchema(globals.ClusterArn, globals.Database); err == nil && snap.MatchesSecret(globals.SecretArn) {
			snapshot = snap
		}
		if ctx, err := c.loadAictx(globals.ClusterArn, globals.Database); err == nil {
			userContext = ctx
		}
	}

	systemPrompt := bedrock.BuildSystemPrompt(globals.Database, globals.BedrockLanguage, userContext, snapshot)

	aiCtx, cancelAI := context.WithTimeout(context.Background(), aiTimeout)
	defer cancelAI()
	var sql string
	var err error
	if external != nil {
		sql, err = external.Ask(aiCtx, model, systemPrompt, []bedrock.Message{{Role: bedrock.RoleUser, Text: prompt}})
	} else {
		sql, err = c.askBedrock(aiCtx, globals.AWSConfig, globals.BedrockModel, systemPrompt, prompt)
	}
	if err != nil {
		if globals.Agent {
			if errors.Is(err, context.DeadlineExceeded) {
				return AgentFailure(stdout, exitTimeout, "TIMEOUT", err.Error(), "")
			}
			return AgentFailure(stdout, exitError, "GENERATION_FAILED", err.Error(), "")
		}
		fmt.Fprintln(stderr, "rdq ask: "+err.Error())
		if errors.Is(err, context.DeadlineExceeded) {
			return exitTimeout
		}
		return exitError
	}

	sql = strings.TrimSpace(sql)
	if sql == "" || isAllSQLComments(sql) {
		if globals.Agent {
			return AgentFailure(stdout, exitError, "GENERATION_FAILED", "The model could not generate runnable SQL.", "Refine the prompt or refresh the schema cache.")
		}
		fmt.Fprintln(stderr, "rdq ask: the model could not generate runnable SQL.")
		if sql != "" {
			fmt.Fprintln(stderr, sql)
		}
		fmt.Fprintln(stderr, "rdq ask: refine the prompt, or run `rdq tui` once to seed the schema cache for this database.")
		return exitError
	}

	// Output targets differ between modes so `rdq ask -n ... | rdq exec
	// --file -` is a usable pipe:
	//   - dry-run: SQL goes to stdout, bare (no header), so stdin on the
	//     right side of the pipe receives a clean SQL stream. --quiet is
	//     ignored here because the whole point of dry-run is to emit SQL.
	//   - execute: SQL is echoed to stderr as `-- Generated SQL:\n<sql>`
	//     so stdout stays a clean result-data stream, matching exec's
	//     "rows affected on stderr" contract. --quiet skips this echo
	//     without affecting error messages.
	if c.DryRun {
		if globals.Agent {
			return agentJSON(stdout, map[string]any{"ok": true, "sql": sql})
		}
		fmt.Fprintln(stdout, sql)
		return exitSuccess
	}
	if !c.Quiet && !globals.Agent {
		fmt.Fprintln(stderr, "-- Generated SQL:")
		fmt.Fprintln(stderr, sql)
	}

	return sqlPipeline{
		name:         "rdq ask",
		generatedSQL: sql,
		yes:          c.Yes,
		output:       c.Output,
		executeSQL:   c.executeSQL,
		loadState:    c.loadState,
		isTerminal:   c.isTerminal,
	}.run(globals, sql, stdin, stdout, stderr)
}

// setDefaultSeams wires production implementations for any seam the caller
// left at its zero value. Tests inject fakes before calling runAsk.
func (c *AskCmd) setDefaultSeams() {
	if c.askBedrock == nil {
		c.askBedrock = defaultAskBedrock
	}
	if c.loadSchema == nil {
		c.loadSchema = schema.LoadCache
	}
	if c.loadAictx == nil {
		c.loadAictx = aictx.LoadContent
	}
	if c.executeSQL == nil {
		c.executeSQL = runner.ExecuteSQLWithConfig
	}
	if c.loadState == nil {
		c.loadState = state.Load
	}
	if c.isTerminal == nil {
		c.isTerminal = defaultIsTerminal
	}
}

// defaultAskBedrock wraps bedrock.Client.Ask so the seam signature matches
// the per-invocation call. Mirrors defaultExecuteSQL's thin-adapter role:
// a fresh Bedrock client per run keeps `command/` independent of any
// long-lived SDK client ownership decisions the TUI might make.
func defaultAskBedrock(ctx context.Context, cfg aws.Config, modelID, systemPrompt, userPrompt string) (string, error) {
	client := bedrock.New(cfg)
	messages := []bedrock.Message{{Role: bedrock.RoleUser, Text: userPrompt}}
	return client.Ask(ctx, modelID, systemPrompt, messages)
}

// isAllSQLComments reports whether every non-empty, non-whitespace line of
// s starts with "--". When Bedrock cannot resolve the request to runnable
// SQL the system prompt (internal/bedrock/prompt.go) instructs it to emit
// a block where every line is an SQL comment. Without this check the
// Data API would accept the payload, return zero rows, and make the run
// look like a silent success.
func isAllSQLComments(s string) bool {
	lines := strings.Split(s, "\n")
	sawContent := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		sawContent = true
		if !strings.HasPrefix(trimmed, "--") {
			return false
		}
	}
	return sawContent
}
