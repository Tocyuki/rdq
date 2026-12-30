# rdq

[![CI](https://github.com/Tocyuki/rdq/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Tocyuki/rdq/actions/workflows/ci.yml)

**RDS Data API Query** — A terminal UI for querying Aurora over the AWS RDS Data API, with Amazon Bedrock, Codex or Pi Agent assistance.

![rdq generating SQL from a prompt, completing customer and city columns, and refining the query with AI to show the five largest orders](docs/tui.gif)

*Generate a query with Ctrl+G, add columns with Ctrl+Space, then ask AI to refine the edited SQL. The demo uses simulated model lists, AI responses and Aurora results.*

> [!WARNING]
> This project is under active development. Features and keybindings may change without notice.

## Overview

`rdq` is a Go-based TUI that wraps the AWS RDS Data API (`ExecuteStatement`) so you can:

- Edit SQL in a multi-line editor and run it against Aurora over HTTPS (no VPC / bastion required)
- See results as a table or JSON, drill into a single row, export to CSV, or yank to the clipboard
- Generate SQL from natural language with Amazon Bedrock, Codex or Pi Agent, with multi-turn chat history within a session
- Get automatic, in-context error explanations whenever a query fails
- Switch between AWS profiles, clusters, secrets, AI providers, models, and response languages without leaving the TUI

The `exec` subcommand runs a single statement one-shot for scripts and CI pipelines, sharing the same safety guards as the TUI. The `ask` subcommand layers AI assistance on top of `exec`: pass a natural-language prompt and `rdq` generates SQL and runs it through the same pipeline.

## Features

### TUI mode (default)

- **Multi-line SQL editor** with line numbers, schema browsing (`F2`), completion (`Ctrl+Space`), formatting (`F3`) and execution of the current statement (`F4`) or whole buffer (`F5` / `^R`)
- **Result viewer** with three sub-modes:
  - **Table view** — vim-style cursor: `j` / `k` for rows, `h` / `l` / `0` / `$` for columns, with horizontal scroll for wide tables and a `▸ ` marker on the active column
  - **JSON view** (`^J` toggle) — viewport with `j` / `k` / `gg` / `G` and `h` / `l` / `0` / `$` for horizontal scroll
  - **Row inspector** (`Enter`) — preserves long values on a single line; scroll vertically with `j` / `k` / `gg` / `G` and horizontally with `h` / `l` / `0` / `$`; footer shows `line N/M`
- **Result navigation** — the table renders visible cells, marks the selection with `›`, and dims NULL values. JSON formatting and syntax highlighting run on first use and are cached until the result changes.
- **vim-style yy yank** copies the current view (table CSV / result JSON / row JSON / explanation) to the system clipboard with an auto-clearing flash confirmation (~2.5 s)
- **CSV export** (`^E`) writes the current result to a timestamped file in cwd
- **SQL history** stored per profile, recallable via the history picker (`^H`) with incremental substring filter. **Favourites**: press `^F` inside the picker to mark / unmark an entry; favourites float to the top of the list and survive across runs

### AI integration (Amazon Bedrock, Codex or Pi Agent)

The TUI and `rdq ask` use Amazon Bedrock by default. All three options require AWS credentials and an Aurora connection. Only Bedrock requires Bedrock permissions.

| Provider | Setup | Model selection |
| --- | --- | --- |
| Amazon Bedrock | Grant the [Bedrock permissions](#required-iam-actions) for your region. | Choose a model in the TUI or pass `--bedrock-model ID`. |
| Codex | Install the [Codex CLI](https://developers.openai.com/codex/cli/), run `codex login` and choose ChatGPT. Check that `codex login status` reports `Logged in using ChatGPT`. | Use the CLI default or pass `--codex-model ID`. API key sessions are rejected. |
| Pi Agent | Configure `pi` on your PATH. Run `pi --list-models` to inspect your catalog. | Use the configured default or pass `--pi-model provider/id`. |

```bash
rdq --ai-provider codex
rdq --ai-provider pi
rdq --ai-provider codex ask --dry-run "Count orders by month"
rdq --ai-provider pi ask --dry-run "Count orders by month"
```

Set `RDQ_AI_PROVIDER` to choose the startup provider across launches. The active provider applies to every AWS profile in the session.

Codex uses an ephemeral, read-only `codex exec` in a temporary directory with user configuration ignored. Pi runs in a temporary directory with tools, MCP, project context and session saving disabled. User-level Pi extensions remain enabled for authentication and model routing. Use only trusted extensions. Tested with Codex CLI 0.180.0 and Pi 1.12.0.

#### Choosing a provider and model

- **Ctrl+O** opens the provider picker. Select Amazon Bedrock, Codex or Pi Agent. Press **Enter** to refresh the catalog and type part of a model name or ID. Results narrow as you type, even if you start typing while the list loads. Search ignores case. Pi also lets you select a provider first to narrow the results.
- **F11** refreshes models for the active provider. Use ↑/↓ to navigate, Enter to confirm or Esc to cancel. The current model is highlighted when available.
- **Tab** on a provider automatically selects the previous model if listed, otherwise the provider default or first listed model. If a previously selected Pi provider disappears, choose another explicitly. Discovery reflects what the CLI or AWS reports. Model access and quota are checked by the service when you send a request.

Provider switches clear AI chat history and preserve editor SQL, which can be included in the next request. The provider and Pi/Codex model choices apply to the current session. Bedrock model and shared response language preferences are saved per AWS profile.

**Data shared with the selected provider** can include the database name, cached schema, AI context, conversation and SQL. F6 can also send result rows or database errors. With Pi, active extensions can also receive this context. Use AI only where sharing this data is permitted. A dry run still sends the generation request and may incur charges or consume plan usage.

#### When the AI cannot see your tables

Press `F2` to check which tables and columns rdq can see. Press `F12` to reload the schema. The TUI keeps a generation request in the editor until a non-empty schema is available. Press Enter to submit after the schema loads.

If the Data API reports an invalid secret, use `Ctrl+\` to select a database credential containing `username` and `password`, then confirm the database. Look for a least-privilege database user. The regional list shows matching `rds-db-credentials/<cluster-resource-id>/...` names first. Confirm the user before selecting it. You can also restart with `rdq --secret` to bypass the saved secret.

#### AI actions

- **Ask AI** (`^G`) — opens an in-place natural-language popup. If the editor already has SQL, the model revises or rewrites that SQL; if it is empty, the model creates a query from scratch. The generated SQL **replaces** the editor contents. Multi-turn chat history is preserved within a session, so follow-ups like "now sort by created_at desc" inherit context. The chat resets when you switch cluster or profile (the previous schema no longer applies). Failed prompts are automatically removed from the history so retries do not duplicate turns
- **F6 = unified review / analyze / explain** — picks the right action based on focus + screen state:
  - Editor focus + non-empty SQL → **review the SQL** (correctness / performance / safety / style)
  - Results focus + result rows → **analyze the result** (counts, distributions, outliers)
  - Results focus + error → **explain the error** (root cause + fix, with the verbatim DB error always shown above the analysis)
- **Background schema fetch** — `information_schema` is fetched and cached so AI prompts can resolve real table / column names without re-querying
- **Per-profile model + language** — choose a Bedrock inference profile / foundation model (`^O`) and a response language (`^L` — Japanese / English / Chinese / Korean / Spanish / French) once and they are remembered

### Connection management

- **AWS profile picker** (`^P`) — incremental substring search over `~/.aws/config` profiles, switch the active credentials without restarting; rebuilds the SDK clients and reloads the cached connection for the new profile
- **Cluster picker** (`^T`) — list Aurora clusters with the Data API enabled in the active region
- **Secret picker** (`^\`) — switch the secret used for the current cluster (read-only ↔ admin etc.) without going through the cluster picker first
- **Automatic cluster→secret resolution** — when picking a cluster the matching secret is found via, in order:
  1. Per-profile cluster→secret cache in `~/.rdq/state.json`
  2. The cluster's `MasterUserSecret` (RDS-managed password)
  3. Secrets tagged `aws:rds:primaryDBClusterArn = <cluster ARN>`
  4. Falling back to a region-wide secret picker
- **Persistent state** — profile / cluster / secret / database / Bedrock model / language are cached so subsequent launches skip the prompts
- **Ephemeral mode for direct credentials** — when no profile name is in play (`AWS_ACCESS_KEY_ID` + `AWS_SECRET_ACCESS_KEY` only), `rdq` walks through the cluster / secret / database pickers from scratch every launch and writes nothing to `~/.rdq/state.json` or the history log. The status bar shows `(direct credentials · ephemeral)` so the mode is visible
- **AWS profile fallback** — when the default credential chain fails, an interactive TUI with no profile specified offers the configured profiles. With no profiles available, rdq prints setup instructions.

### Safety features

The TUI and the one-shot `exec` / `ask` commands share the same guards so destructive SQL is hard to run by accident:

- **Read-only mode** (default **on** for fresh profiles) — only `SELECT` / `WITH` / `SHOW` / `EXPLAIN` / `DESCRIBE` / `DESC` / `TABLE` / `VALUES` can execute. Everything else is rejected before the request reaches AWS. `EXPLAIN` is allowed only when the explained statement is itself read-only (`EXPLAIN ANALYZE` executes it; use `DESCRIBE` instead of MySQL's `EXPLAIN <table>`), `SELECT ... INTO` is rejected, and every `;`-separated statement must pass. Statements are checked under both PostgreSQL and MySQL lexing rules, so MySQL-only constructs (`/*! ... */` executable comments, backslash escapes, `#` comments) cannot hide a write.
  - Toggle with **`F8`** in the TUI; the status bar shows a **`RO`** marker when it is on.
- **Production environment flag** — per profile. When set, the TUI switches to a warning theme (red borders and a **PRODUCTION** banner), so destructive statements stand out visually before you run them.
- **Destructive-statement confirmation** — `DELETE` / `UPDATE` without a top-level `WHERE` clause, `TRUNCATE`, and any multi-statement input open a confirmation prompt with the exact statement. Nothing is sent to AWS until you acknowledge it. The guard understands line / block comments, string literals, quoted identifiers and dollar-quoted strings, so `UPDATE t SET col = '-- just a string'` is not misclassified as "commented-out WHERE", and a `WHERE` that only appears inside a subquery does not count.

Flags are stored per profile in `~/.rdq/state.json` and survive restarts.

## Installation

### Homebrew Cask (recommended for macOS)

```bash
brew install --cask Tocyuki/tap/rdq
```

### `go install`

```bash
go install github.com/Tocyuki/rdq/cmd/rdq@latest
```

#### Troubleshooting: `sum.golang.org` verification failure

If `go install` fails with a message like:

```
verifying module: ... reading https://sum.golang.org/lookup/...: 404 Not Found
server response: not found: ...: Failed to connect to github.com port 443: Connection refused
```

the module itself is fine — `sum.golang.org` just failed to reach GitHub when it tried to compute the checksum for a freshly tagged version. It usually clears on its own within a few hours.

Workarounds, in order of preference:

1. **Retry after a few minutes / hours.** Most of the time the checksum database catches up without any action from you.
2. **Bypass the checksum database for this install only:**
   ```bash
   GOSUMDB=off go install github.com/Tocyuki/rdq/cmd/rdq@latest
   ```
3. **Skip the module proxy entirely and pull from GitHub directly:**
   ```bash
   GOPROXY=direct GOSUMDB=off go install github.com/Tocyuki/rdq/cmd/rdq@latest
   ```
4. If none of the above work, install the [Homebrew Cask](#homebrew-cask-recommended-for-macos) or grab a [prebuilt release binary](#prebuilt-release-binaries).

> Do **not** set `GOSUMDB=off` permanently in your shell profile — it disables supply-chain integrity checks for every Go module you install, not just `rdq`. Scope it to the single command instead.

### Prebuilt release binaries

Download the tarball for your OS / arch from the [GitHub Releases page](https://github.com/Tocyuki/rdq/releases) and extract the `rdq` binary onto your `$PATH`.

### Build from source

Requires Go 1.25+.

```bash
git clone https://github.com/Tocyuki/rdq.git
cd rdq
make build           # builds ./rdq
./rdq --help
```

## Usage

### Quick start

```bash
rdq
```

`rdq` with no arguments launches the TUI. If the default credential chain fails and you have named AWS profiles, select one from the picker. Use `rdq -p` to open the picker directly when `AWS_PROFILE` is unset, or `rdq -p NAME` to reuse a specific profile and its cached connection.

### Global flags

| Flag | Short | Description |
| --- | --- | --- |
| `--profile` | `-p` | AWS profile (falls back to `AWS_PROFILE`). Pass without a value for an interactive picker. |
| `--cluster` | | Aurora cluster ARN. Pass without a value for an interactive picker. |
| `--secret` | | Secrets Manager secret ARN. Pass without a value for an interactive picker. |
| `--database` | | Database name. Pass without a value to pick from history or enter manually. |
| `--ai-provider` | | `bedrock` (default), `codex` or `pi` (env: `RDQ_AI_PROVIDER`). |
| `--pi-model` | | Optional Pi provider/model ID (env: `RDQ_PI_MODEL`). |
| `--codex-model` | | Optional Codex model ID (env: `RDQ_CODEX_MODEL`). |
| `--bedrock-model` | | Override the cached Bedrock model ID (env: `RDQ_BEDROCK_MODEL`). |
| `--bedrock-language` | | Override the shared AI response language (env: `RDQ_BEDROCK_LANGUAGE`). |
| `--debug` | `-d` | Verbose logging. |

### Agent and automation interface

For Claude Code, Codex, Cursor and other tools, use `--agent` to skip interactive pickers and read one compact JSON object from stdout. Check both the exit code and `ok`. Keep stderr separate for diagnostics. Normal CLI defaults are unchanged.

```bash
rdq status --agent
rdq check --agent 'SELECT id FROM users ORDER BY id'
rdq schema tables --agent
rdq schema describe public.users --agent
rdq schema search email --agent
rdq schema relations public.users --agent
rdq exec --agent --limit 2 --offset 0 'SELECT id, name FROM users ORDER BY id'
rdq ask --agent --dry-run 'Count orders by month'
```

`status` and `check` run locally without AWS credentials. `status` reports the resolved target and profile policy, omitting the secret ARN. `configured` checks that connection settings are present. It does not prove access. An unclassified profile returns `production: null`. `check` classifies SQL using the same read-only and confirmation rules as execution. Inspect `blocked` and `requires_confirmation` even when `ok` is true. It does not validate syntax or database permissions.

`schema` reads live metadata using the selected credentials. Qualify ambiguous table names with the schema. Relations include visible incoming and outgoing foreign key columns. These three commands also accept `--json` and default to JSON.

A paged result with more rows available looks like this.

```json
{"ok":true,"columns":["id","name"],"rows":[[1,"Alice"],[2,null]],"row_count":2,"updated":-1,"elapsed_ms":12,"has_more":true,"next_offset":2}
```

- Match cells to column names by index, including duplicate names. `updated` is -1 for a result set and otherwise reports affected rows. `ask` includes the generated `sql`. With `--dry-run`, it returns only `ok` and `sql`.
- `--limit N` and `--offset N` use [ordered SELECT paging](#large-results) with a lookahead row. Use the returned `next_offset` with exactly the same query. For `ask`, pass the generated SQL to `exec` for subsequent pages.
- `--max-rows N` and `--max-bytes N` cap successful agent query output. Zero disables each cap. The byte budget includes the trailing newline. Only complete rows are returned. If the metadata or first row cannot fit, the command returns an `OUTPUT_LIMIT` error after execution. Errors are outside this budget. Without `--limit`, truncated results have `has_more: true` but no continuation offset.
- Errors use `{"ok":false,"error":{"code":"…","message":"…","hint":"…","retryable":false}}`. See [exit codes](skills/rdq-exec/references/EXIT_CODES.md). Do not automatically repeat writes after timeouts or output failures.
- To keep ordinary output formats without prompts, pass `--non-interactive`. Both batch modes use explicit target flags or saved settings without modifying the saved connection. Supply missing options with values. Profile history and SQL guards still apply.
- Use `-o json --compact` for a single-line array of objects or `-o jsonl` for one object per line. Both require unique column names. For large exports, use `rdq exec --non-interactive -o jsonl --page-size 100 'SELECT id FROM users ORDER BY id'`. A failed export may leave partial output.

### exec subcommand

One-shot SQL execution for scripts, CI pipelines, and ad-hoc queries. Shares the same read-only gate, destructive-statement confirmation, and per-profile history with the TUI (see [Safety features](#safety-features)).

```bash
rdq exec "SELECT COUNT(*) FROM users"
rdq exec --file query.sql --output json
cat migration.sql | rdq exec --file -
rdq exec "DELETE FROM sessions WHERE expires_at < NOW()" --yes
```

| Flag | Short | Default | Description |
| --- | --- | --- | --- |
| `<sql>` (positional) | | | SQL statement. Mutually exclusive with `--file`. |
| `--file` | `-f` | | Read SQL from a file. Pass `-` to read from stdin. |
| `--output` | `-o` | `table` | Output format: `table` (psql-style), `json`, `jsonl`, or `csv`. |
| `--page-size` | | `0` | Stream CSV or JSONL in batches of at most this many rows. Zero disables paging. |
| `--yes` | `-y` | `false` | Skip confirmation for `DELETE` / `UPDATE` without `WHERE`, `TRUNCATE`, and multi-statement input. Required in non-interactive shells. |

For writes, `(N rows affected)` is printed to **stderr** so `stdout` stays clean for piping (`rdq exec ... > out.json`).

| Exit code | Meaning |
| --- | --- |
| `0` | Success |
| `1` | AWS / execution error |
| `2` | Usage error (empty SQL, `--file` + positional, unreadable file) |
| `3` | Read-only mode blocked a write statement |
| `4` | Destructive statement not confirmed (`--yes` missing in non-TTY, or interactive rejection) |
| `5` | Timed out after two minutes |

### Large results

The [RDS Data API limits a result set to 1 MiB](https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/data-api.troubleshooting.html). For larger results, use a single read-only `SELECT` with a stable, unique sort order such as `ORDER BY created_at, id`. Omit outer `LIMIT`, `OFFSET`, `FETCH` and locking clauses.

- In the TUI, press `F10` to read 100 rows at a time. With results focused, press `]` for the next page or `[` for the previous page. Search, copy, analysis and CSV export use only the displayed page.
- To export all pages, run the following command. Check the exit status before using the file. A failed export can leave a partial CSV.

```bash
rdq exec --page-size 100 -o csv 'SELECT id, email FROM users ORDER BY id' > users.csv
```

Press `P` in paged results to fetch the next page in the background. This adds Data API calls even if you never navigate to that page. Press `P` again to stop prefetching. It starts disabled and resets when you switch connections. A prefetched page reflects the data at fetch time.

Each request runs the query again with `LIMIT` and `OFFSET`. If a batch exceeds the response limit, rdq halves the batch size and retries at the same offset. Subsequent pages of that query reuse the smaller batch size. If one row is too large, select fewer columns or split the value. Each CLI request has its own two-minute timeout.

Use paging only for repeatable reads without side effects. rdq checks for an outer `ORDER BY` but cannot verify uniqueness. The requests do not share a snapshot. Concurrent changes or ties can cause skipped or repeated rows, and large offsets can slow queries.

### ask subcommand

One-shot natural-language → SQL → execute flow for ad-hoc "count the rows" questions and CI pipelines that want Aurora answers without hand-writing SQL. The generated statement is funnelled through the same read-only gate, destructive-statement confirmation, and per-profile history as `exec`.

```bash
rdq ask "count active users signed up this week"
rdq ask "top 10 slowest queries in pg_stat_statements" --output json
rdq ask -q "list the schemas"                                                # result-only output
rdq ask -n "delete sessions expired before 2026-01-01" | rdq exec --file -   # dry-run → pipe
rdq --profile writable ask -y "delete sessions expired before 2026-01-01"
```

| Flag | Short | Default | Description |
| --- | --- | --- | --- |
| `<prompt>` (positional, variadic) | | | Natural-language request. Multiple tokens are joined with spaces so quoting is optional. |
| `--output` | `-o` | `table` | Result output format: `table` (psql-style), `json`, `jsonl`, or `csv`. |
| `--dry-run` | `-n` | `false` | Print the generated SQL to stdout (bare, no header) and exit without executing. Handy for piping into `rdq exec --file -`. |
| `--quiet` | `-q` | `false` | Suppress the `-- Generated SQL:` echo on stderr. Error messages and `(N rows affected)` still go to stderr. Ignored with `--dry-run`. |
| `--yes` | `-y` | `false` | Skip confirmation for destructive statements (same rules as `exec`). |

In ordinary execution mode, unless you use `--quiet`, the generated SQL is echoed to **stderr** as `-- Generated SQL:\n<sql>` so `stdout` stays a clean data stream for piping. A first run against a new database is more accurate if you have already seeded the schema cache: launch `rdq tui` once and let the background fetch populate `~/.rdq/schema/<hash>.json`. Without a cached snapshot the model may reply "Cannot generate SQL" — in that case `rdq ask` surfaces the model's reason and exits 1 instead of running an empty statement.

The exit-code table above (`exec` subcommand) applies to `ask` as well:

| Exit code | Meaning |
| --- | --- |
| `0` | Success (or `--dry-run` print) |
| `1` | AI generation / execution error, or the model could not generate runnable SQL |
| `2` | Usage error (empty prompt, missing model when using Bedrock) |
| `3` | Read-only mode blocked a write statement |
| `4` | Destructive statement not confirmed |
| `5` | Timed out (AI 90s, Data API 2m) |

### TUI keybindings

#### Global

| Key | Action |
| --- | --- |
| `F5` / `^R` | Execute the whole editor buffer |
| `F12` | Reload the schema from the database and update the disk cache |
| `F10` | Run an ordered SELECT in [pages](#large-results). Use `[` and `]` in results to navigate. |
| `Tab` | Move focus between editor and results pane |
| `^J` | Toggle table / JSON view |
| `Enter` | Open row inspector (in table view) / close inspector |
| `^G` | Ask AI — edit/rewrite the current SQL, or generate one from scratch |
| `F6` | Review / analyze / explain — picks the right one from current focus + state |
| `^P` | Switch AWS profile |
| `^T` | Switch cluster |
| `^\` | Switch secret for the current cluster |
| `^O` | Switch AI provider, then search models or press Tab for automatic selection |
| `F11` | Search models for the current provider |
| `^L` | Switch AI response language |
| `^H` | SQL history picker (substring filter; `^F` toggles favourite on selected entry) |
| `^E` | Export the current result to CSV in the working directory |
| `F8` | Toggle read-only mode (shows a `RO` marker in the status bar while on) |
| `Esc` | Close the active overlay, stop waiting for a running request, or clear an error. The database may still execute the SQL after cancellation. Check the outcome before retrying writes. |
| `?` | Toggle full help |
| `^C` | Quit |

#### SQL editor

| Key | Action |
| --- | --- |
| `F2` | Browse cached tables and columns. Type to filter the list. |
| `Ctrl+Space` | Complete a keyword, table or column at the cursor. Type a table name followed by a dot to narrow the choices. Some terminals send this key as `Ctrl+@`. |
| `F3` | Break top-level clauses onto separate lines without changing case or literal text. |
| `F4` | Run the semicolon-delimited statement at the cursor with the usual read-only and confirmation checks. |

Use the arrow keys or Page Up/Down to navigate the schema or completion menu. Press `Enter` or `Tab` to insert, or `Esc` to close. On narrow terminals the menu fills the editor pane. If PostgreSQL and MySQL disagree on statement boundaries, `F4` leaves the SQL unexecuted.

#### Search results

In table or JSON view, press `/`, type a case-insensitive substring and press `Enter`. Use `n` and `N` to move between matches. Press `Esc` in the prompt to cancel editing, or outside it to clear highlights.

#### Table view (results focus)

| Key | Action |
| --- | --- |
| `j` / `↓` | Next row |
| `k` / `↑` | Previous row |
| `l` / `→` | Next column (with horizontal scroll for wide tables) |
| `h` / `←` | Previous column |
| `0` / `Home` | Jump to first column |
| `$` / `End` | Jump to last column |
| `Enter` | Open row inspector |
| `v` | Preview the full cell, with indentation for JSON. Use inspector navigation and `yy` to copy the original text. |
| `p` | Pin the current column on the left. Press again on the pinned column to release it. |
| `C` | Filter column names by substring. Submit an empty filter to restore all columns. |
| `t` | Copy the current result as tab-separated values with a header row. |
| `c` | Copy the selected cell without truncation. Strings retain whitespace and line breaks. Binary values copy as `<blob N bytes>`. |
| `yy` | Yank entire result as CSV |

The column filter affects the table and its search. The JSON view, row inspector, TSV and CSV include all columns on the current page.

#### Row inspector (after `Enter`)

| Key | Action |
| --- | --- |
| `j` / `k` / `↓` / `↑` | Scroll one line |
| `gg` / `G` | Jump to top / bottom |
| `h` / `l` / `←` / `→` | Horizontal scroll (4 cells) |
| `0` / `$` / `Home` / `End` | Jump to left / right edge |
| `yy` | Yank current row JSON |
| `Enter` / `Esc` | Close inspector |

Long values stay on a single line, so use `h` / `l` / `0` / `$` to scroll across wide JSON values — the same navigation as the JSON view.

#### JSON view (`^J`) and explanation overlay (after `F6` on an error)

| Key | Action |
| --- | --- |
| `j` / `k` | Scroll one line |
| `gg` / `G` | Jump to top / bottom |
| `h` / `l` | Horizontal scroll (4 cells) |
| `0` / `$` | Left edge / right edge |
| `yy` | Yank current view |
| `Esc` | Close overlay |

All pickers (profile / cluster / secret / AI provider / model / language / history) support **type-to-filter incremental search** with substring matching. Selection happens with `Enter`; `Esc` cancels. Inside the history picker, `^F` marks/unmarks an entry as a favourite (★).

### AI workflow examples

**Generate and refine a query as shown in the demo**

1. Choose a model with `Ctrl+O`. In an empty editor, press `Ctrl+G`, type “List order IDs and totals.” and press `Enter`.
2. At the end of `SELECT id, total`, type `, c` and press `Ctrl+Space`. Type `u` and press `Tab` to insert `customer`. Repeat with `, c` and select `city`. These suggestions come from the cached schema and local SQL keywords.
3. Press `Ctrl+G` again and enter “Show only the 5 largest orders, highest total first.” The AI receives the edited SQL, including both added columns.
4. Review the selected columns, `ORDER BY total DESC` and `LIMIT 5`. Press `F5` to run the query and `Enter` to inspect a row.

**Edit or generate SQL from natural language**:

1. Press `^G` from the editor → enter a natural-language prompt → `Enter`
2. If the editor already has SQL, the model revises or rewrites it; otherwise it creates SQL from scratch
3. The generated SQL **replaces** the editor contents (the previous draft is preserved in `^H` history if you ran it)
4. Review and press `F5` to execute
5. Press `^G` again to refine: "now group by month and sort desc" — the model sees the current SQL and previous turns

**Review the SQL you just wrote**:

1. With the editor focused and a SQL statement on screen, press `F6`
2. An optional **focus area** prompt appears — type something like `performance` or `index usage` to narrow the review, or press `Enter` with an empty prompt for a general review
3. The model returns a markdown review (correctness / performance / safety / style) inside the result pane

**Analyze a query result**:

1. Run a query that returns rows
2. Press `Tab` to focus the results pane
3. Press `F6` → an optional focus area prompt appears (same as review); press `Enter` with an empty prompt for a general summary, or type something like `outliers` to narrow the analysis
4. The model summarises counts, distributions, outliers and surfaces notable patterns

**Explain an error**:

1. Run a SQL statement that fails — the error is shown in the results pane
2. Press `Tab` to focus results, then `F6`
3. The model returns `## Database error` (verbatim DB error) + `## Analysis` (root cause + suggested fix)

### Cluster ↔ Secret matching

If your cluster uses RDS-managed master passwords (`MasterUserSecret`), the matching secret is selected automatically. If your secrets are managed by Terraform / IaC and the picker still asks every time, simply select the right secret once and `rdq` will remember the pairing in `~/.rdq/state.json` for next time.

### Direct credentials (ephemeral mode)

When you start `rdq` without a profile name in play (no `--profile`, no `AWS_PROFILE`, but `AWS_ACCESS_KEY_ID` + `AWS_SECRET_ACCESS_KEY` are exported), the TUI runs in **ephemeral mode**:

- Status bar shows `(direct credentials · ephemeral)`
- Cluster / secret / database pickers run from scratch every launch
- Nothing is written to `~/.rdq/state.json` or the SQL history file
- Switching to a named profile from inside the TUI (`^P`) re-enables persistence

## Agent Skills (`rdq skills`)

`rdq` ships an [Agent Skill](https://agentskills.io/specification) — `rdq-exec` —
that teaches AI agents (Claude Code, GitHub Copilot, OpenAI Codex, …) how to
use `status`, `check`, `schema`, `exec` and `ask` with `--agent`. It covers formats, exit codes, and
the read-only / destructive-statement guards that the CLI enforces.

```bash
rdq skills list           # show bundled skills
rdq skills install        # deploy to ~/.agents/skills/
rdq skills status         # check installed version vs. binary version
rdq skills update         # reinstall when the binary ships a newer version
rdq skills uninstall      # remove
```

Once installed, agents that read `~/.agents/skills/` (Claude Code, etc.) can
invoke `rdq exec` directly from natural-language requests like *"count the
rows in the orders table"* without you having to paste the CLI manual into
their context window each time.

The `skills` subcommand does **not** need AWS credentials. Powered by
[Songmu/skillsmith](https://github.com/Songmu/skillsmith).

## State files

| Path | Purpose |
| --- | --- |
| `~/.rdq/state.json` | Per-profile cache: cluster ARN, secret ARN, database, Bedrock model, response language, cluster→secret map, database history, plus the `isReadOnly` / `isProduction` safety flags |
| `~/.rdq/history.jsonl` | SQL execution history (append-only JSONL); each entry stores its profile + database so the picker can filter |
| `~/.rdq/schema/<hash>.json` | Cached `information_schema` snapshot per (cluster, database) pair, reused only with the same secret ARN |

Override locations with `RDQ_STATE_FILE`, `RDQ_HISTORY_FILE`, `RDQ_SCHEMA_DIR` if needed.

In **ephemeral mode** (direct credentials, no profile name) none of these files are touched.

## AWS Profile resolution

`rdq` picks the active profile through the following branches:

| Invocation | Result |
| --- | --- |
| `rdq -p value` | Use `value` |
| `rdq -p` (no value) + `AWS_PROFILE=foo` | Use `foo` (skip the picker — env wins) |
| `rdq -p` (no value), env unset | Open the interactive fuzzy picker |
| `rdq` (no flag) + `AWS_PROFILE=foo` | Use `foo` |
| `rdq` (no flag) + `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` (no `AWS_PROFILE`) | Use the SDK default credentials chain → **ephemeral mode** |
| `rdq` or `rdq tui` in a terminal, no profile specified, default credentials unavailable, named profiles present | Open the profile picker and load the selected profile’s cached connection |
| `rdq` (no flag), nothing configured | Friendly error message + exit 1 |

Inside the TUI, `^P` opens the profile picker again at any time. Switching to a named profile from ephemeral mode re-enables persistence and history.

### Aurora region

rdq uses the AWS SDK region settings (`AWS_REGION`, `AWS_DEFAULT_REGION` or the profile’s `region`). If unset, rdq looks for a region in the explicit or cached RDS cluster ARN. On interactive startup, if the region is still unknown, enter the region hosting your Aurora cluster. Press Enter to accept the suggested SSO region only if it matches the cluster location.

For example, run `AWS_REGION=ap-northeast-1 rdq -p` for Tokyo. Inside the TUI, a newly selected profile without a configured region or cached cluster inherits the current region. Non-interactive commands never prompt for a region.

## Prerequisites

- AWS credentials configured (`~/.aws/credentials`, SSO, env vars, ...)
- An Aurora cluster with the [Data API enabled](https://docs.aws.amazon.com/AmazonRDS/latest/AuroraUserGuide/data-api.html)
- IAM permissions — see the table and policy example below

### Required IAM actions

| IAM Action | Service | When `rdq` calls it | Resource scope |
| --- | --- | --- | --- |
| `rds:DescribeDBClusters` | RDS | Cluster picker; `^T` in TUI | `*` (enumeration) |
| `secretsmanager:ListSecrets` | Secrets Manager | Secret picker | `*` (enumeration) |
| `secretsmanager:DescribeSecret` | Secrets Manager | Resolving `MasterUserSecret` display name | Secret ARN |
| `secretsmanager:GetSecretValue` | Secrets Manager | Required by the Data API backend on every `ExecuteStatement` | Secret ARN |
| `rds-data:ExecuteStatement` | RDS Data API | SQL execution (TUI / `exec` / `ask`) + `information_schema` fetch | Cluster ARN |
| `bedrock:ListInferenceProfiles` | Bedrock | List regional Bedrock inference profiles | `*` |
| `bedrock:ListFoundationModels` | Bedrock | Fallback model list (AI features only) | `*` |
| `bedrock:InvokeModel` | Bedrock Runtime | Ask / Review / Explain / Analyze via the Converse API | Inference profile ARN + foundation model ARN(s) |
| `sts:GetCallerIdentity` | STS | Only when `--debug` / `-d` is passed | `*` |

- **Bedrock** permissions cover model discovery and inference. Skip them when using only Codex or Pi.
- `sts:GetCallerIdentity` is only consulted with `--debug`; omit it for hands-off deployments.
- `secretsmanager:GetSecretValue` is not called by `rdq` directly — the RDS Data API service internally fetches credentials with it whenever `ExecuteStatement` runs, so the caller principal still needs the permission.

### Minimum IAM policy example

Replace `${cluster_arn}`, `${secret_arn}`, and `${bedrock_model_arn}` with your own ARNs. For cross-region Bedrock inference profiles, grant `bedrock:InvokeModel` on both the profile ARN and the foundation model ARN in every destination region the profile routes to.

<details>
<summary>Click to expand the policy JSON</summary>

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "RdqEnumeration",
      "Effect": "Allow",
      "Action": [
        "rds:DescribeDBClusters",
        "secretsmanager:ListSecrets"
      ],
      "Resource": "*"
    },
    {
      "Sid": "RdqSecretAccess",
      "Effect": "Allow",
      "Action": [
        "secretsmanager:DescribeSecret",
        "secretsmanager:GetSecretValue"
      ],
      "Resource": "${secret_arn}"
    },
    {
      "Sid": "RdqDataAPI",
      "Effect": "Allow",
      "Action": "rds-data:ExecuteStatement",
      "Resource": "${cluster_arn}"
    },
    {
      "Sid": "RdqBedrockOptional",
      "Effect": "Allow",
      "Action": [
        "bedrock:ListInferenceProfiles",
        "bedrock:ListFoundationModels"
      ],
      "Resource": "*"
    },
    {
      "Sid": "RdqBedrockInvokeOptional",
      "Effect": "Allow",
      "Action": "bedrock:InvokeModel",
      "Resource": [
        "${bedrock_model_arn}",
        "arn:aws:bedrock:us-east-1::foundation-model/*",
        "arn:aws:bedrock:us-west-2::foundation-model/*"
      ]
    },
    {
      "Sid": "RdqDebugOptional",
      "Effect": "Allow",
      "Action": "sts:GetCallerIdentity",
      "Resource": "*"
    }
  ]
}
```

</details>

Drop the `RdqBedrock*` statements when you do not use Bedrock, and drop `RdqDebugOptional` when you do not run with `--debug`.

## Tech stack

| Component | Library |
| --- | --- |
| Language | Go 1.25 |
| AWS SDK | [aws-sdk-go-v2](https://github.com/aws/aws-sdk-go-v2) (rds, rdsdata, secretsmanager, sts, bedrock, bedrockruntime) |
| CLI framework | [Kong](https://github.com/alecthomas/kong) |
| TUI framework | [Bubble Tea](https://github.com/charmbracelet/bubbletea) + [Bubbles](https://github.com/charmbracelet/bubbles) + [Lipgloss](https://github.com/charmbracelet/lipgloss) |
| Pre-TUI fuzzy pickers | [go-fuzzyfinder](https://github.com/ktr0731/go-fuzzyfinder) |
| In-TUI picker filtering | Custom literal substring matcher injected into [bubbles/list](https://github.com/charmbracelet/bubbles) (deliberately chosen over fuzzy matching for predictable command-palette-style search) |
| Syntax highlighting | [chroma](https://github.com/alecthomas/chroma) |
| Clipboard | [atotto/clipboard](https://github.com/atotto/clipboard) |
| LLM | [Amazon Bedrock Converse API](https://docs.aws.amazon.com/bedrock/latest/userguide/conversation-inference.html), Codex CLI and Pi Agent CLI |

## Implementation status

| Feature | Status |
| --- | --- |
| `rdq` (TUI default) | ✅ Implemented |
| `rdq tui` | ✅ Implemented |
| `rdq exec <sql>` (one-shot CLI) | ✅ Implemented |
| `rdq ask <prompt>` (one-shot CLI) | ✅ Implemented |
| `rdq status`, `rdq check`, `rdq schema` and `--agent` | ✅ Implemented |
| `rdq skills` (Agent Skill distribution) | ✅ Implemented (rdq-exec) |
| Vim mode editor | 🚧 Planned |
| Visual selection / `dd` / `p` | 🚧 Planned |

## Development

```bash
git clone https://github.com/Tocyuki/rdq.git
cd rdq
make hooks            # one-time: install the pre-commit gofmt guard
make build            # build ./rdq
./rdq --help

make fmt              # gofmt -w .
make check            # fmt-check + vet + test -race (mirrors CI)
```

`make check` is the exact set of steps the CI "Go" job runs, so a
green `make check` locally means a green CI. The `make hooks` target
installs a tiny pre-commit hook (`.githooks/pre-commit`) that runs
`gofmt -l` on any staged Go files — it catches the most common "red
CI" mistake before the commit lands without slowing down
`git commit` with test runs.

See [AGENTS.md](AGENTS.md) for the layered architecture overview.

## License

This project is licensed under the MIT License. See [LICENSE](LICENSE) for details.
