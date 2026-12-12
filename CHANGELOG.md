# Changelog

## Unreleased · 0.1.0-dev

- Bootstrap the Go module, Phase 1 behavioral registry, architecture decisions, threat model and baseline CI.
- Introduce `init`, `doctor`, `verify` and `version` for Linux, strict configuration and schema-versioned local check results.
- Add independent black-box cases, two standalone pricing modules and an intentionally racy counter.
- Preserve existing executables during single-command verification and handle snapshots with unusable Git metadata.
- Add end-to-end tests for a fresh Git and Go project, defect detection and repair, failure handling, process cleanup and repository integrity.
- Disable Go telemetry in temporary tool homes to prevent background writes from racing cleanup.
