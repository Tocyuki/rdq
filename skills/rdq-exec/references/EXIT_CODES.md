# rdq agent exit codes

With `--agent`, parse the single JSON object on stdout even on failure. Check the process status as well. A broken output stream can prevent delivery of the response.

| Exit | Example codes | Action |
| --- | --- | --- |
| 0 | Success | Inspect `ok`, then the command fields. For `check`, examine `blocked` and `requires_confirmation`. |
| 1 | `CONFIG_ERROR`, `CREDENTIALS_REQUIRED`, `EXECUTION_FAILED`, `NOT_FOUND` | Diagnose the selected target, credentials, permissions or SQL. |
| 1 | `GENERATION_FAILED` | Check the selected AI provider, CLI installation, login and model. For Codex use ChatGPT login. Keep the requested provider when troubleshooting. |
| 1 | `RESULT_TOO_LARGE` | For a repeatable ordered SELECT, use `--limit` or project fewer columns. A single oversized row may need to be split. |
| 1 | `OUTPUT_LIMIT`, `ENCODING_FAILED` | The SQL already ran. Check the outcome before changing output options. |
| 2 | `INVALID_ARGUMENT`, `CONNECTION_REQUIRED`, `MODEL_REQUIRED`, `AMBIGUOUS_TABLE` | Fix the invocation, supply missing settings or qualify the table. For `MODEL_REQUIRED`, set the Bedrock model. |
| 3 | `READ_ONLY` | Stop. Respect the profile policy. |
| 4 | `CONFIRMATION_REQUIRED` | Stop. Show the SQL and its consequences. Only pass `--yes` with explicit authorization. |
| 5 | `TIMEOUT` | The request timed out. The database may still have run the statement. |

Example failure:

```json
{"ok":false,"error":{"code":"READ_ONLY","message":"read-only mode blocks non-SELECT statements","hint":"Use a read-only query.","retryable":false}}
```

No current error authorizes an automatic retry of the identical request. For ordinary CLI output, diagnostics go to stderr. A failed streaming export may already have written rows to stdout.
