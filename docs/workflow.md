# Local workflow

The standalone `doctor` and `verify` commands perform one check sequence. Only `plan`, `run`, `resume`, `status` and `cancel` use durable state. The [quick start](../README.md#run-a-workflow) uses a committed task and an existing suite. Operators remain responsible for specification, independent criteria and review.

## Inputs and candidate

Run from the clean Git root of a Go module with a committed `.sdlc/config.json`, `go.mod` and `INTENT.md` (or `--intent path`). The intent must be nonempty UTF-8, at most 32 KiB. Supply a unique `--id` of 1–64 ASCII letters, digits, dots, underscores or hyphens starting with a letter or digit. Use the same project, ID and absolute `--state-dir` on every call. The state root defaults to `~/.local/state/sdlc`. It must be private, owned by the current user and outside the checkout. Use a local Linux filesystem supporting file locks, hard links, atomic rename and directory sync.

The plan fixes the commit, task, policy, backend settings and limits. Under the workflow ID the engine creates these files and directories.

- `source/` contains the original tracked regular files, checked against Git blob IDs. Untracked and ignored files do not become inputs. Links, submodules and checkout filters that change the bytes are unsupported.
- `candidate/` contains the editable copy. The engine omits Git metadata, original `*_test.go` files and the top-level `.sdlc`, `.github`, `.codex`, `.agents`, `acceptance` and `e2e` trees. Each check sequence uses a separate copy with the originals restored. New unit tests are allowed. Attempts to replace withheld files block verification.
- `journal.json` records the plan and ordered observations, including attempt keys, timestamps, check results, candidate digests and normalized backend events. A `cancel` file records a stop request.

Review changes against the original **editable subset**. The candidate intentionally omits files and must never be copied over the whole repository. The workflow does not publish or apply generated changes. The separately authorized integration command only advances a protected bare ref after committed-tree verification. Keep the worker isolated through review. Private copies, checksums and separate conversations provide no protection against a malicious process running as the same user.

## Transitions

`run` starts an initialized workflow. `resume` requires a started workflow with an unfinished checkpoint. Both normally continue until stopped. `--step` runs at most one external operation, either one whole check sequence or one agent attempt. Local retry and review decisions can follow that operation in the same invocation.

| From | To | Guard |
| --- | --- | --- |
| INITIALIZED | BASELINE_CHECK | Recorded plan, unchanged checkout and snapshots, reserved baseline operation |
| BASELINE_CHECK | IMPLEMENTING | Complete configured pass on the reconstructed original tree |
| IMPLEMENTING | VERIFYING | Reserved attempt, valid completed backend turn, normal exit 0, candidate differs from the original editable tree and applicable budgets hold |
| VERIFYING | REMEDIATING | Observed candidate check violation with attempts left |
| REMEDIATING | IMPLEMENTING | Remaining budget, same inputs and restricted feedback from the failed check |
| VERIFYING | REVIEWING | All checks pass for the recorded candidate in policy order, with no missing or skipped results |
| REVIEWING | AWAITING_APPROVAL | Source and candidate rechecked. Independent review still required |
| Active | BLOCKED | Bad baseline, ambiguous intent, verification defect, backend or authorization failure, missing usage under a cap, changed inputs, invalid output, unchanged proposal or uncertain execution |
| Active | FAILED | Exhausted attempts, time, history, workspace, token or estimated cost budget |
| Active | CANCELLED | Operator stop, SIGINT or SIGTERM |

A healthy native baseline checks existing behavior. Add `--suite` and `--digest` at planning time for [independent original and candidate observations](independent-verification.md). A passing candidate can still misunderstand the task, skip tests inside a Go package or subvert a harness. `REVIEWING` is a local consistency step. No automated review or acceptance decision occurs. All four stopped states are final in this version.

## Recovery

One writer holds a nonblocking lock for each running workflow. Each operation has a unique key such as `implement-2`. Its start is saved before dispatch. Its result and resulting transition are published together by syncing a temporary journal, renaming it and syncing the directory. Reads replay the bounded history and check its checksum, identity and transition guards. A checksum detects accidental corruption. It cannot authenticate an observation.

- Check `status --format json` after an interruption. It reads the last published checkpoint and does not rerun checks. Inspect `workflow.state`, `in_flight`, `attempts` and `reason`. Command status `passed` on a read means the read succeeded.
- Resume after a completed operation to reuse that result. A live writer prevents concurrent resume. A reservation left by a dead writer yields `BLOCKED` with `unknown_effect_outcome` on resume. Inspect the worker, stop any remaining children and reconcile effects before explicitly planning new work. The CLI cannot guarantee exactly-once execution or cleanup after SIGKILL.
- `cancel` works between operations and from another terminal during a run. The writer observes a durable request, signals its child context and stops. A caller that times out waiting for the lock should check `status`. An interrupted active run exits 130.
- Address a blocked or failed run separately. The engine never retries an ambiguous outcome or requests broader permissions. Check the installed CLI and selected version for `backend_unavailable` or `backend_version`. Resolve an `authorization` denial with the appropriate authority.

## Budgets and review

Set these options at planning time. `sdlc plan --help` lists all flags. Reported duration options use nanoseconds. Check and agent observations use milliseconds.

| Option | Default and enforcement |
| --- | --- |
| `--timeout`, `--agent-timeout` | 30 minutes from plan creation including idle time (max 24h), 5 minutes per agent including version probe (max 1h). Expiry is observed when running. Each Go check also has its own configured timeout. Cleanup can take additional time. |
| `--max-attempts` | 2, allowed 1–10. Each reserved turn counts, including failed launches. Only an observed candidate violation opens a retry. Ordinary Go nonzero exits can also indicate dependency problems. |
| `--max-concurrent` | 1, allowed 1–32. The first plan fixes the slot count for a state root. Later plans must match. A busy root rejects new runs without dispatch. Separate roots are independent. |
| `--max-history-events` | 64, allowed 2–64 per workflow. Before dispatch reserve space for start, completion and a terminal event. Journal hard limit 2 MiB. A first-attempt pass needs seven records. |
| `--max-workspace-bytes` | 64 MiB per tree, max 1 GiB. At most 20,000 entries. Checks apply during copies and scans. A worker quota must bound transient writes, accumulated plans and caches. |
| `--max-tokens` | Disabled by default. Sum input and output after each turn. Cached input is a subset. Missing usage with a cap blocks. |
| `--max-cost-usd`, `--usd-per-million` | Disabled by default. A cost cap requires a positive blended price per million tokens. Both token and cost limits can overshoot during a single turn. An exact match permits verification and prevents another dispatch. |
| `--reasoning`, `--retry-reasoning` | Medium effort by default. An optional higher effort applies only on later attempts after an observed check violation. There is no claim of savings. |
| `--model`, `--codex-version` | Model from the backend unless specified. The adapter checks the exact CLI version, default `0.172.0-alpha.2`. An override requires operator validation of the protocol. |

The engine retains bounded history and snapshots locally until the operator retires the workflow. Use a separate retention policy and hard resource controls on the host. Cost is an estimate. Provider limits are needed for hard billing controls.

[Governance](governance.md) operates separately on approved commits. [Experiment settings](metrics.md) allow a model change during remediation, prespecified review sampling, cost estimates and matched replays. Every new workflow pins the running verifier binary. A binary change blocks further execution under that plan.
