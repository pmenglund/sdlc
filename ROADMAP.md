# Roadmap and release gates

A gate needs observed behavior and review of the listed evidence. The [Phase 1 report](docs/development-log/phase-1-status.md) describes the verifier. The [Phase 1.1 log](docs/development-log/2026-12-12-e2e.md) records the downstream lifecycle checks.

| Phase | Exit criteria | Evidence or next work |
| --- | --- | --- |
| 0 · Foundation | Initial registry, trust model, contributor rules, architecture decisions, CI definition and independent test contract exist. | Review [decisions](docs/adr/) and [threats](docs/threat-model.md). Remote CI execution is a separate observation. |
| 1 · Deterministic verification | Four commands build from source. All P1 criteria pass locally. Invalid configuration, missing tools, incorrect logic, formatting, vet, compilation, timeout and interruption cannot yield success. | Reproduce the [verification procedure](docs/verification.md) including negative fixtures, race runs and the candidate self-check. No release trust is inferred. |
| 1.1 · Downstream lifecycle | A new Git repository and Go module pass verification, fail for a known defect and pass again after repair. Negative cases demonstrate bounded failure and unchanged worktrees. | Run the [E2E suite](e2e/) directly and through the standard CI package pattern. |
| 2 · Workflow | A durable state machine rejects illegal transitions and false agent success. Crash and restart tests show no duplicate completed effects. Each retry consumes budget. Cancellation and denial stop execution. | Begin with one persisted transition and recovery tests. Then add the small execution boundary, a pinned Codex adapter, event capture and budget accounting. Keep live work in restricted workers. |
| 3 · Independent verification | A protected suite detects an intentionally wrong candidate at the expected baseline. Missing requirement checks, weakened tests and mismatched source or test digests prevent acceptance. | Separate specification, verification and implementation inputs. Record exact provenance, authorized exceptions and independently reproduced evidence. Audit test strength with surviving mutants. |
| 4 · Governance | A separate trusted executor rejects forbidden imports, modified policy, disabled CI, forged evidence, wrong approvals and credential reads in real isolation tests. | Enforce risk floors, protected CI and independent review. Only a separately authorized policy can enable automated acceptance or merge. |
| 5 · Optimization | Matched replays include failures and overhead. A prespecified quality floor holds before adopting any efficiency improvement. | OpenTelemetry export, bounded retention, measured model routing, reasoning escalation and sampled review experiments. |

## Deferred verification work

Before depending on each new check, pin its tools, test unavailable and timeout paths and demonstrate a defect it detects. Priorities are `govulncheck ./...` with a controlled database, `go list -deps -json ./...` for import rules, independent integration and API tests, targeted fuzz/property and mutation tests, then performance and resource budgets. Conditional selection and bounded parallelism need explicit dependencies and evidence for each omission.

The first release still needs independent review, protected CI configuration, a vetted toolchain and a distribution/attestation decision. Do not promote a development binary using its own result.
