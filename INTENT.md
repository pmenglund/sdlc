# Intent

Help teams delegate routine work on Go repositories to Codex while retaining independent control of correctness, architecture, security and cost. Distribute one versioned `sdlc` binary. Keep project requirements and additive policy in the consuming repository. A team should be able to change its agent or prompting strategy without rewriting acceptance logic.

Agents propose code, tests and evidence. Deterministic software evaluates the observations that trusted executors make. A human or an independently authorized service controls changes to that evaluation and decides what can merge.

## What success looks like

- A new user can initialize a Go module, diagnose missing tools, run the same checks locally and in CI and explain each failure from the result.
- Increasing autonomy preserves requirement coverage, defect detection, security boundaries and architectural quality. Measure total cost and time per independently accepted task, including failed work.
- A future reviewer can reproduce a decision from the original revision, approved specification, test and policy revisions, toolchain, execution settings and observed results. Unavailable measurements stay unknown.
- Review effort shifts in response to observed risk and verification quality. Unclassified changes receive conservative treatment. Credential, trust-root and enforcement changes always require independent human approval.

## Phase 1 contract

Work from the root of a single Go module on Linux or macOS. Never infer success from an agent message, a test name, code coverage or an absent result. See the [registry](.sdlc/requirements.json) for measurable criteria.

| ID | Observable behavior |
| --- | --- |
| P1-001 | Initialize the project without overwriting policy or following a policy directory link. |
| P1-002 | Reject ambiguous, excessive, unsupported or weaker configuration before executing a tool. |
| P1-003 | Diagnose missing prerequisites in a noninteractive preflight. |
| P1-004 | Execute the fixed Go checks, detect violations and require a complete pass. Allow a project to add the race detector. |
| P1-005 | Bound child execution and captured output, handle cancellation and distinguish unavailable execution from detected violations. |
| P1-006 | Publish a versioned binary, consistent exit codes, human output and a machine-readable result separate from diagnostics. |
| P1-007 | Minimize inherited environment, avoid shell evaluation and expose the local trust assumptions. |
| P1-008 | Demonstrate the full CLI lifecycle in a fresh Git repository. Detect a defect, accept the repaired behavior on recheck and preserve the downstream worktree. |
| P1-009 | Run native setup, preflight and verification on macOS and Linux. Preserve check order, file safety, cancellation, temporary home isolation and the CLI result contract on each host. |
| P1-010 | Create a disposable Go repository from this checkout in one command. Demonstrate a passing baseline, a specific unit failure and recovery using the same tests and policy. |

## Phase 2 contract

The local workflow takes an operator-supplied task, policy and existing tests. It checks the original project before dispatch. Human review remains mandatory.

| ID | Observable behavior |
| --- | --- |
| P2-001 | Persist and replay guarded transitions. Reject corrupt history, duplicate writers, skipped checks and acceptance by declaration. |
| P2-002 | Bind a clean Git revision to private source and candidate copies. Restore original tests for verification. Block changes to recorded inputs. |
| P2-003 | Run fresh Codex implementation turns through a narrow interface. Check the version, parse bounded structured events and distinguish denial, ambiguity, suspect tests and execution failures. |
| P2-004 | Cancel active or idle work and resume only from completed checkpoints. Never repeat an uncertain or completed operation automatically. |
| P2-005 | Bound time, retries, parallel work, snapshots and history. Account for optional usage and cost. Permit higher reasoning effort only after a failed candidate check. |
| P2-006 | Exercise a complete CLI workflow in a fresh repository. Verify baseline, wrong, unchanged and repaired candidates, leaving the original project intact and a passing candidate pending review. |

## Verification and governance contract

| ID | Observable behavior |
| --- | --- |
| P3-001 | Generate bounded independent CLI cases from external examples with unique requirement IDs, criteria, source and risk. Reject missing tests. |
| P3-002 | Verify exact original and candidate Git trees against the same pinned suite. Distinguish wrong output from missing execution. Record reproducible evidence. |
| P3-003 | Recheck the independent suite in workflows. Block a modified suite and keep its expectations outside agent instructions. |
| P4-001 | Enforce direct module import boundaries and classify actual changes. Apply external risk floors without reducing built-in scrutiny. |
| P4-002 | Require pinned controls and the exact verifier, signed CI and risk-specific approvals. Reproduce evidence before acceptance or an explicitly enabled atomic fast-forward. |
| P4-003 | Deny guest access to host credentials and protected files. Fail closed on disabled CI, skipped steps and mismatched job identities. |
| P5-001 | Report failed attempts, measured durations, usage and estimates. Export bounded OTLP traces and leave unavailable cost denominators unknown. |
| P5-002 | Stage matched replays with explicit model and effort settings, compare results against a prior quality threshold and record sampled review outcomes. |

## Validation and release readiness

| ID | Observable behavior |
| --- | --- |
| P6-001 | Run the same five synthetic trials offline or with explicit permission on a dedicated live Codex worker. Surface denials and record usage without retaining private session content. |
| P6-002 | Export only a verified pending snapshot and exercise a downstream change through remediation, signed approval and an authorized local fast-forward. |
| P6-003 | Verify this project with a previous verifier and replay its implementation change through a disposable workflow. |
| P6-004 | Reject leaked worker credentials, redirected integration refs, unsafe signing keys and mismatched protected CI sources. |
| P6-005 | Measure selected workflows including failed and blocked tasks. Preserve unknown costs and require independent evidence for acceptance. |
| P6-006 | Build repeatable versioned Linux packages and require independent approval, live evidence and provenance before publishing. |

## Production adoption

| ID | Observable behavior |
| --- | --- |
| P7-001 | Require a pinned Codex executable, isolated login home, controlled worker image and explicit consent before dispatch. Stop on authorization failure. Bind live reports to the measured distribution and worker identities. |
| P7-002 | Use a digest-pinned local container with bounded input and resources. Reject missing checks, invalid receipts, mutable tags and altered sources. Execute as non-root without host mounts, inherited credentials, network or host fallback. Preserve the worker choice across checkpoints. |
| P7-003 | Publish to a new approved branch and reuse only a matching PR. Inspect current CI and reject unsigned, redirected, stale or unprotected merges. |
| P7-004 | Exercise customer ID normalization, time zone rollover and CSV handling in fresh projects. Report signed outcomes, request counts, retries, latency and estimated cost separately from negative controls. |
| P7-005 | Require pinned live controls and representative reports before publication. Verify provenance and version, source and binary digests on receipt. |
| P7-006 | Obtain consent before initializing a Go module policy. Validate existing policy without replacement. Inspect workflow state and next steps without dispatch or path disclosure. |
| P7-007 | Offer offline repository skills for drafting intent, specifications and plans on macOS and Linux. Install only by request, preserve local edits on update and include the same skills in the disposable sample. |

## Release constraints

A durable workflow must establish independent criteria before substantive implementation. A regression must fail on the original source for the intended behavior. Compare refactors to an unchanged baseline. Record impossible baselines and require an authorized exception. Protect tests, policy, evidence and credentials with separate identities. Enforce transitions, bounded retries, cancellation and recovery outside agents. Escalate model effort only after a classified implementation failure. Never use escalation to overcome an authorization decision.

Architectural rules should express exact package boundaries, approved importers and dependency constraints. Review qualitative concerns separately. Choose roles proportionally, and compare any replacement backend or relaxation of review against a representative baseline with sampled human audits.

## Scope limits

This is a focused engineering tool for Go projects. CI remains responsible for scheduling and isolation. Model training, an IDE, distributed workflow infrastructure, general agent hosting, a comprehensive vulnerability scanner and formal proof are out of scope. Humans retain responsibility for ambiguity, exceptions, sensitive changes and residual risk. Local orchestration and independently operated acceptance have distinct authority. The project has no trusted release yet. See [milestones](ROADMAP.md).
