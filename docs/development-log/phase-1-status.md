# Phase 1 status · 2026-12-12

**Local verification passed on Go 1.27.5, Linux/amd64.** The project is at the Phase 1 boundary. No autonomous workflow has started.

## Implemented and observed

| Requirement | Observation |
| --- | --- |
| P1-001 · Initialization | Exclusive creation, one winner under concurrency, no overwrite or linked-directory write |
| P1-002 · Configuration | 17 invalid black-box variants rejected before invoking tools, plus package tests for bounded reads and strict parsing |
| P1-003 · Doctor | Missing configuration, module and tool failures block success |
| P1-004 · Verification | Required order, format, build, vet, wrong-total and real race failures detected. Skips cannot pass. Single-command binaries preserved. |
| P1-005 · Execution | Missing tools, deadlines, signal cancellation, child cleanup and output limits exercised |
| P1-006 · CLI | Four commands, stable exit codes, text and JSON v1, CI output separation |
| P1-007 · Environment | Literal arguments, filtered dummy credential and private temporary home verified by package tests |

All seven IDs have local observations. A separate specification-first session tested the public behavior of P1-001 through P1-006. Package tests supplement this, including P1-007 and real race detection. Mapping or passing these cases cannot prove behavioral completeness.

## Results and decisions

- The independent session passed **32 black-box cases** without skips. Direct runs passed **48** standard and **49** race-enabled leaf cases, including those same 32. Formatting, module tidiness, build, vet and workflow lint passed.
- The candidate's `doctor` and `verify --ci` passed on this repository, including the required race check. Two local unstamped builds matched byte for byte. See the [record](2026-12-12-local.json) and [experiment log](2026-12-12.md).
- The [decisions](../adr/) select one standard-library binary, strict JSON, an immutable minimum check list and bounded sequential Linux processes. Codex execution is deferred. No external Go dependencies were added.

## Assurance and remaining work

This is **bootstrap assurance**. Both sessions shared the account, checkout and build cache. The candidate ran its own checks. Local records lack authentication, immutable source binding and independent approval. Hosted CI was configured and linted, but has not been observed running. Arbitrary Go code requires an operator-supplied isolation boundary.

No durable workflow, live backend, retry engine, protected independent suite, automated requirement verdict, architectural policy, vulnerability scan, risk engine, privileged approval, merge path, authenticated evidence store or optimization telemetry is implemented.

**Recommended next increment** — After reviewing this baseline, define one persisted workflow transition with rejection tests for invalid prerequisites and a crash/restart test proving completed effects are not repeated. Keep model execution disabled during that increment.
