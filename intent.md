# Intent

Help teams delegate routine work on Go repositories to Codex while retaining independent control of correctness, architecture, security and cost. Distribute one versioned `sdlc` binary. Keep project requirements and additive policy in the consuming repository. A team should be able to change its agent or prompting strategy without rewriting acceptance logic.

Agents propose code, tests and evidence. Deterministic software evaluates the observations that trusted executors make. A human or an independently authorized service controls changes to that evaluation and decides what can merge.

## What success looks like

- A new user can initialize a Go module, diagnose missing tools, run the same checks locally and in CI and explain each failure from the result.
- Increasing autonomy preserves requirement coverage, defect detection, security boundaries and architectural quality. Measure total cost and time per independently accepted task, including failed work.
- A future reviewer can reproduce a decision from the original revision, approved specification, test and policy revisions, toolchain, execution settings and observed results. Unavailable measurements stay unknown.
- Review effort shifts in response to observed risk and verification quality. Unclassified changes receive conservative treatment. Credential, trust-root and enforcement changes always require independent human approval.

## Phase 1 contract

Work from the root of a single Go module on Linux. Never infer success from an agent message, a test name, code coverage or an absent result. See the [registry](.sdlc/requirements.json) for measurable criteria.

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

## Constraints on later phases

A durable workflow must establish independent criteria before substantive implementation. A regression must fail on the original source for the intended behavior. Compare refactors to an unchanged baseline. Record impossible baselines and require an authorized exception. Protect tests, policy, evidence and credentials with separate identities. Enforce transitions, bounded retries, cancellation and recovery outside agents. Escalate model effort only after a classified implementation failure. Never use escalation to overcome an authorization decision.

Architectural rules should express exact package boundaries, approved importers and dependency constraints. Review qualitative concerns separately. Choose roles proportionally, and compare any replacement backend or relaxation of review against a representative baseline with sampled human audits.

## Scope limits

This is a focused engineering tool for Go projects. CI remains responsible for scheduling and isolation. Model training, an IDE, distributed workflow infrastructure, general agent hosting, a comprehensive vulnerability scanner and formal proof are out of scope. Humans retain responsibility for ambiguity, exceptions, sensitive changes and residual risk. Phase 1 offers local verification only. See [milestones](ROADMAP.md).
