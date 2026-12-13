# Roadmap and release gates

A gate needs observed behavior and review of the listed evidence. The [Phase 1 report](docs/development-log/phase-1-status.md) describes the verifier. The [Phase 1.1 log](docs/development-log/2026-12-12-e2e.md) records the downstream lifecycle checks.

| Phase | Exit criteria | Evidence or next work |
| --- | --- | --- |
| 0 · Foundation | Initial registry, trust model, contributor rules, architecture decisions, CI definition and independent test contract exist. | Review [decisions](docs/adr/) and [threats](docs/threat-model.md). Remote CI execution is a separate observation. |
| 1 · Deterministic verification | Four commands build from source. All P1 criteria pass locally. Invalid configuration, missing tools, incorrect logic, formatting, vet, compilation, timeout and interruption cannot yield success. | Reproduce the [verification procedure](docs/verification.md) including negative fixtures, race runs and the candidate self-check. No release trust is inferred. |
| 1.1 · Downstream lifecycle | A new Git repository and Go module pass verification, fail for a known defect and pass again after repair. Negative cases demonstrate bounded failure and unchanged worktrees. | Run the [E2E suite](e2e/) directly and through the standard CI package pattern. |
| 2 · Workflow | A durable state machine rejects illegal transitions and false agent success. Crash and restart tests show no duplicate completed effects. Each retry consumes budget. Cancellation and denial stop execution. | [Local tests](docs/development-log/2026-12-13-phase-2.md) exercised recovery, budgets and retry with a Codex test double. An authorized live turn in an isolated worker remains unverified after HTTP 403. Review the adapter and worker before relying on live execution. |
| 3 · Independent verification | A protected suite detects an intentionally wrong candidate at the expected baseline. Missing requirement checks, weakened tests and mismatched source or test digests prevent acceptance. | [Implemented for Go commands under WASI](docs/independent-verification.md). Wrong outputs, missing tests, modified suites and stale revisions were rejected. Broader platform harnesses and independent mutation audits remain open. |
| 4 · Governance | A separate trusted executor rejects forbidden imports, modified policy, disabled CI, forged evidence, wrong approvals and credential reads in real isolation tests. | [Local controls](docs/governance.md) tested with isolated guests, ephemeral signers and a bare integration repository. GitHub status enforcement was tested with API fixtures. Real trust provisioning, independent release review and protected deployment remain open. |
| 5 · Optimization | Matched replays include failures and overhead. A prespecified quality floor holds before adopting any efficiency improvement. | [Replay and measurement commands](docs/metrics.md) exercised on matched synthetic tasks, including failed attempts and sampled review. No new model strategy adopted. A live representative cohort and billing reconciliation remain open. |

The [Phases 3–5 record](docs/development-log/2026-12-13-gates.md) separates implemented mechanisms, local tests and deployment gates. No development build has passed a production trust review.

## Deferred verification work

Before depending on each new check, pin its tools, test unavailable and timeout paths and demonstrate a defect it detects. Priorities are `govulncheck ./...` with a controlled database, broader build contexts for import rules, independent integration and API tests, targeted fuzz/property and mutation tests, then performance and resource budgets. Conditional selection and bounded parallelism need explicit dependencies and evidence for each omission.

The first release still needs independent review, protected CI configuration, a vetted toolchain and a distribution/attestation decision. Do not promote a development binary using its own result.
