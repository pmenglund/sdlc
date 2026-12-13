# Changelog

## Unreleased · 0.1.0-dev

- Bootstrap the Go module, Phase 1 behavioral registry, architecture decisions, threat model and baseline CI.
- Introduce `init`, `doctor`, `verify` and `version` for Linux, strict configuration and schema-versioned local check results.
- Add independent black-box cases, two standalone pricing modules and an intentionally racy counter.
- Preserve existing executables during single-command verification and handle snapshots with unusable Git metadata.
- Add end-to-end tests for a fresh Git and Go project, defect detection and repair, failure handling, process cleanup and repository integrity.
- Disable Go telemetry in temporary tool homes to prevent background writes from racing cleanup.
- Add local `plan`, `run`, `resume`, `status` and `cancel` commands, Git snapshots, an atomic journal, bounded Codex turns and verification before manual review.
- Extend JSON v1 with workflow events, usage, estimates and blocked or pending outcomes. A pending review returns exit 4.
- Test restart, abrupt termination, failed baselines, retries, authorization denial, budgets and candidate integrity without live model access.
- Generate independent CLI tests from external examples and check immutable Git inputs in WASI with pinned wazero and a Go 1.27 toolchain.
- Enforce package boundaries and risk floors. Reproduce signed evidence, check protected CI decisions and optionally advance a preloaded bare integration repository.
- Report measured execution costs, export OTLP JSON, stage matched trials and require sampled review before marking their quality threshold met.
