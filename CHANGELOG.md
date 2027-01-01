# Changelog

## [v0.0.13](https://github.com/Tocyuki/rdq/compare/v0.0.12...v0.0.13) - 2026-12-31

- fix(tui): recover AWS startup and load schema before SQL generation by @Tocyuki in https://github.com/Tocyuki/rdq/pull/41

## [v0.0.12](https://github.com/Tocyuki/rdq/compare/v0.0.11...v0.0.12) - 2026-12-29

- feat: add paged queries, TUI editing tools and an agent CLI by @Tocyuki in https://github.com/Tocyuki/rdq/pull/37
- docs(readme): add an animated tour of the rdq TUI by @Tocyuki in https://github.com/Tocyuki/rdq/pull/39
- feat(ai): add Codex and Pi support with searchable model selection by @Tocyuki in https://github.com/Tocyuki/rdq/pull/40

## Unreleased

- Add Codex with ChatGPT login and Pi Agent alongside Bedrock for TUI assistance and `rdq ask`.
- Choose an AI provider with Ctrl+O, search its live model catalog with F11, or press Tab in the provider picker to select a model automatically.
- Add structured `--agent` output, non-interactive target resolution, local `status` and `check`, and live `schema` commands.
- Add paged reads, CSV and JSONL streaming, compact JSON and output limits.
- Add editor completion, SQL formatting, statement execution, schema browsing, result navigation, cell preview and copying.

## [v0.0.11](https://github.com/Tocyuki/rdq/compare/v0.0.10...v0.0.11) - 2026-11-06

- Edit current SQL from Ask AI popup by @Tocyuki in https://github.com/Tocyuki/rdq/pull/33
- Harden SQL safety gates and fix concurrency, schema, and UI correctness bugs by @Tocyuki in https://github.com/Tocyuki/rdq/pull/35
- refactor!: remove GUI mode and make rdq a TUI-only tool by @Tocyuki in https://github.com/Tocyuki/rdq/pull/36

## [v0.0.10](https://github.com/Tocyuki/rdq/compare/v0.0.9...v0.0.10) - 2026-06-24

- feat(ai): per-(cluster, database) prompt context for Bedrock calls by @stdhkr in https://github.com/Tocyuki/rdq/pull/27
- Fix Claude Opus 4.7 and 4.8 Bedrock temperature requests by @Tocyuki in https://github.com/Tocyuki/rdq/pull/32

## [v0.0.9](https://github.com/Tocyuki/rdq/compare/v0.0.8...v0.0.9) - 2026-05-11
- feat(ai): auto-run AI-generated read-only SQL behind a settings toggle by @stdhkr in https://github.com/Tocyuki/rdq/pull/28
- feat: publish Homebrew Cask releases by @Tocyuki in https://github.com/Tocyuki/rdq/pull/26

## [v0.0.8](https://github.com/Tocyuki/rdq/compare/v0.0.7...v0.0.8) - 2026-05-01
- feat(cli): add -v/--version flag by @Tocyuki in https://github.com/Tocyuki/rdq/pull/23
- feat(gui): table editor + dedicated SQL editor route by @stdhkr in https://github.com/Tocyuki/rdq/pull/25

## [v0.0.7](https://github.com/Tocyuki/rdq/compare/v0.0.6...v0.0.7) - 2026-04-27
- feat(skills): ship rdq-exec Agent Skill via Songmu/skillsmith by @Tocyuki in https://github.com/Tocyuki/rdq/pull/21

## [v0.0.6](https://github.com/Tocyuki/rdq/compare/v0.0.5...v0.0.6) - 2026-04-23
- fix(gui): harden localhost API against local-process abuse by @Tocyuki in https://github.com/Tocyuki/rdq/pull/19

## [v0.0.5](https://github.com/Tocyuki/rdq/compare/v0.0.4...v0.0.5) - 2026-04-21
- feat(ask): one-shot natural-language SQL subcommand by @Tocyuki in https://github.com/Tocyuki/rdq/pull/16
- feat(schema): filter system-owned schemas, group GUI sidebar, fix TUI status-bar clipping by @Tocyuki in https://github.com/Tocyuki/rdq/pull/17

## [v0.0.4](https://github.com/Tocyuki/rdq/compare/v0.0.3...v0.0.4) - 2026-04-21
- ci(tagpr): skip bundle push when tagpr is cutting a tag by @Tocyuki in https://github.com/Tocyuki/rdq/pull/14

## [v0.0.3](https://github.com/Tocyuki/rdq/compare/v0.0.2...v0.0.3) - 2026-04-21
- feat: rdq exec CLI, IAM docs, frontend embed guard, and go install @latest GUI support by @Tocyuki in https://github.com/Tocyuki/rdq/pull/9
- ci(tagpr): fix shell injection on PR body with apostrophe by @Tocyuki in https://github.com/Tocyuki/rdq/pull/11
- ci(tagpr): re-checkout release PR branch via actions/checkout by @Tocyuki in https://github.com/Tocyuki/rdq/pull/13

## [v0.0.2](https://github.com/Tocyuki/rdq/compare/v0.0.1...v0.0.2) - 2026-04-21
- feat: add GUI mode (browser-based SQL client) with find-in-page, safety gates, and resizable layout by @Tocyuki in https://github.com/Tocyuki/rdq/pull/5
- fix(ci): sync frontend lockfile and add frontend CI job by @Tocyuki in https://github.com/Tocyuki/rdq/pull/7

## [v0.0.1](https://github.com/Tocyuki/rdq/commits/v0.0.1) - 2026-04-15
- docs: add English README and MIT license by @Tocyuki in https://github.com/Tocyuki/rdq/pull/1
- feat(gui): add browser-based SQL client mode by @Tocyuki in https://github.com/Tocyuki/rdq/pull/2
- feat(ci): introduce tagpr + GoReleaser release pipeline by @Tocyuki in https://github.com/Tocyuki/rdq/pull/3
