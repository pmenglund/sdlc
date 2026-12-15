# Changelog

## Unreleased · 0.1.0-dev

- Use `INTENT.md` as the default task file for `sdlc plan`, the sample repository and the bundled skills. For existing projects, rename the tracked file or pass its current path with `--intent`.
- Bundle three offline Codex skills for intent, specification and planning. Opt in with `init --skills` or `onboard`, and use `skills install` or `skills update` in existing projects. The pricing sample includes the same skills.
- Add `./scripts/sample-repo.sh` to create a disposable Go repository with passing and failing branches for local validation on macOS and Linux.
- Support native macOS builds of `sdlc` for `onboard`, `init`, `doctor`, `verify` (including `--ci` and configured race checks) and `version`. Workflow, worker, governance and release operations remain Linux-only.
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
- Export verified candidates into fresh private directories and benchmark selected workflows, preserving unknown usage.
- Add five offline and opt-in live downstream trials, a previous-verifier check and a local replay of the project change.
- Preserve completed turn usage after a rejected verification. Require private signing keys, prevent redirected ref updates and support branch-bound GitHub checks.
- Prepare reproducible Go 1.27.5 Linux archives for amd64 and arm64 and a manually gated release workflow with build attestations.
- Add interactive `onboard` and read-only `inspect` with state-specific recovery guidance.
- Run clean snapshots and workflow checks in a pinned offline Docker worker. Stage approved live trial turns inside a separate Bubblewrap sandbox.
- Create or reuse a GitHub pull request, observe its exact CI run and require signed evidence and strict branch protection for hosted merge.
- Add representative downstream benchmarks, release qualification for both live reports and independent distribution verification.
