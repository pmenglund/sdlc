# Workflow

## Phase 1 behavior

One local invocation parses command options and, for doctor and verify, validates the configuration and module root. Checks run serially with a fresh timeout for each. On the first violation, execution failure or cancellation, later checks remain visibly skipped. The CLI returns a verdict and exits. A new invocation repeats the checks. There are no durable transitions, automatic retries, approvals or agent calls.

## Proposed Phase 2 transition guards

The following contract is design work. Build and test the persistence boundary before connecting a model. Introduce independent baselines and authorization as their infrastructure becomes available. Keep acceptance disabled until all its guards are enforceable.

| From | To | Required observation |
| --- | --- | --- |
| INITIALIZED | SPECIFYING | Stable task ID, original source snapshot, trusted policy and resource limits recorded |
| SPECIFYING | DESIGNING_TESTS | Explicit requirement IDs, criteria, non-goals and ambiguity decisions reviewed |
| DESIGNING_TESTS | BASELINE_CHECK | Independent suite frozen and tied to approved requirements |
| BASELINE_CHECK | IMPLEMENTING | Expected baseline observed or an authorized exception recorded, attempt reserved |
| IMPLEMENTING | VERIFYING | Candidate snapshot captured by the orchestrator with an execution record |
| VERIFYING | REMEDIATING | Reproducible implementation failure classified against intact checks |
| REMEDIATING | IMPLEMENTING | Next attempt reserved within all budgets, findings supplied without write access to tests |
| VERIFYING | REVIEWING | Complete trusted results for exactly this candidate and policy |
| REVIEWING | AWAITING_APPROVAL | Risk policy requires additional review |
| REVIEWING or AWAITING_APPROVAL | ACCEPTED | All risk, provenance and review gates satisfied on unchanged inputs |
| Active | BLOCKED | Denied authorization, suspect verification, unresolved specification or unavailable infrastructure |
| Active | FAILED or CANCELLED | Exhausted budget or terminal error, or a cancellation request with cleanup recorded |

A blocked task needs an authorized resolution and revalidation of invalidated inputs before resuming. A rejected candidate cannot be accepted by replaying an old review. No terminal state grants merge permission.

## Recovery design

Use one writer per workflow. Persist the intended effect and a unique key before invoking a process. Record completion and the resulting transition together. On restart, reuse a recorded completion. Reconcile an ambiguous in-flight operation with the external executor, or block for review if its outcome cannot be determined. A blind retry cannot provide exactly-once semantics.

Test invalid edges, concurrent resume, a crash on either side of dispatch, stale observations, an agent claiming success, retry exhaustion and termination during execution. Distinguish a bad implementation from a broken test, unavailable worker, ambiguous requirement or denied action. Only the first may trigger automatic implementation remediation.

## Budgets and review

Today only command time, serial execution and captured output are bounded by the runner. Eventually enforce overall and per-agent deadlines, concurrency, retry, disk and retention limits with a supervisor. Record model usage and prices separately. Delayed provider accounting gives best-effort token and cost caps unless the provider supports an enforceable limit. Reserve before dispatch. Stop when required cost data or budget is unavailable.

Classify the actual diff with externally approved rules. Combine floors and project additions by maximum scrutiny. Treat ambiguous changes conservatively. The proposed policy allows automated checks for non-executable documentation (R0), independent automated verification for localized behavior (R1), independent and adversarial review plus human approval for APIs, dependencies, persistence, concurrency and architecture (R2), and mandatory human authorization for security, destructive operations and control changes (R3). No tier enables automatic merge by default.
