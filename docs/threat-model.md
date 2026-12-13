# Threat model

The candidate, agents, tests, project configuration, dependencies and tool output can be mistaken or malicious. The operator supplies a trusted Linux or macOS host, binary, PATH, cache, checkout and time limits for local verification. Workflows and governance require Linux. For untrusted input the host must provide a disposable isolation boundary. There is currently no trusted acceptance service.

| Boundary and failure | Present defense | Residual risk and required control |
| --- | --- | --- |
| Context independence · implementation biases tests | Independent specification-first black-box session for the bootstrap | A shared model may repeat a misconception. Audit surviving mutants and sample human review. |
| Workspace · candidate edits protected files | Exclusive initialization, Git blob checks, private snapshots, restored tests and policy, and before/after tree digests. | Same identity can rewrite code, tests, config and tools. Separate read-only inputs, immutable snapshots and private workspaces. Git worktrees share administrative state. |
| Permissions · arbitrary tests obtain credentials | Small child environment, temporary home, offline Go resolution and fixed commands | Files, process state, network, host sockets and caches may remain accessible. Use separate unprivileged identities, denied egress and fresh workers with no secrets. |
| Availability · hung tools or flooding | Per-root execution slots, per-workflow serial execution, deadlines, process group cancellation, bounded output and history | Escaped processes, memory, CPU and disk need supervisor quotas and worker teardown. |
| Integrity · forged success or changed source | Every required check needs an observed pass. Outputs are separate from the structured report. | Reports are unsigned and mutable. A digest identifies bytes only. Trusted CI must bind exact source, tests, policy, tools, environment and approvals and authenticate records externally. |
| Authority · weaker checks, modified CI or self-approval | The governance command pins control files and verifier, verifies role signatures, reproduces observations and requires explicit integration authority. | Pin policy and role keys externally. Local policy selection, malicious issuers or compromised CI cannot provide a reliable trust root. |

Independent WASI guests also face a capability boundary. Synthetic probes exercised forbidden file reads, writes and environment access. Those probes do not establish host process isolation. Production worker identities, secret storage and branch permissions still require external validation.

## Bootstrap and response

The first trusted release will require independent review of the build, pinned dependencies, runner image, branch protections and provenance. Use that separately held release to verify later candidates, including changes to the verifier. No release has crossed this gate.

On denial, halt the affected operation and record the control, actor, revision, time and redacted error. Ask the appropriate authority to resolve the cause. Preserve evidence outside the candidate. The workflow persists a blocked state on a recognized denial. Diagnosis of arbitrary tool failures can be incomplete. Never weaken sandboxing, repeat under elevated model effort or use an alternate channel to obtain a denied outcome.

Regression criteria for real isolation include denied reads of a synthetic credential held outside the worker, failed writes to protected tests and policies, invalidation of tampered or mismatched evidence and refusal to merge when required checks are absent. An environment-variable test alone cannot demonstrate these properties.
