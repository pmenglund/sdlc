# Verification and acceptance

## What a local pass establishes

Run `sdlc onboard`, `init`, `skills`, `doctor`, `verify` and `version` from a source build on Linux or macOS. Each verification uses the host's native Go build constraints. A pass on one host leaves code selected only on the other host untested. The Linux-only workflow, independent verification and approval commands require a separate Linux environment.

The caller supplied a readable policy and a regular root `go.mod`. The fixed checks completed in sequence and each returned a passing observation. The project can request an extra race check. It cannot use this configuration to remove a core check or run an arbitrary command.

| Check | Arguments | Pass condition |
| --- | --- | --- |
| formatting | `gofmt -l .` | Exit 0 and no stdout, including whitespace |
| build | `go build ./...` | Exit 0 |
| vet | `go vet ./...` | Exit 0 |
| unit | `go test -count=1 ./...` | Exit 0, Go test result cache disabled |
| race | `go test -race -count=1 ./...` | Exit 0 when required |

The runner passes literal arguments. It supplies fixed `GOFLAGS=-buildvcs=false` for Go commands, adding `-o=/dev/null` only for build to avoid replacing an executable in a single-command project. It selects the local toolchain, disables Go environment files, workspaces, module downloads and VCS fetching, and provides a temporary home and temp directory. PATH and absolute build/module cache paths come from the operator. Go may use its compilation cache.

Go 1.27 can start a background process that writes telemetry counters after the main tool exits. Before starting a tool the runner writes `off` to `.config/go/telemetry/mode` on Linux or `Library/Application Support/go/telemetry/mode` on macOS, relative to the temporary home. The operator's settings remain unchanged. Recheck the mode with the downstream test on each Go upgrade because the location and format of that file belong to the toolchain.

Gofmt traverses the directory independently of package selection. The Go package pattern follows active build constraints and excludes nested modules, vendor contents and testdata. A package with no tests can still pass. Doctor checks for a regular module file and probes tools. It does not validate dependencies, run the compiler, guarantee race support or authenticate the binaries.

Each command runs in its own process group. A deadline or cancellation kills the group. Waiting for orphaned pipes is bounded by a one-second wait delay. Each Go check stream retains at most 16 KiB while continuing to drain. Git snapshot commands allow up to 4 MiB of stdout and Codex execution allows 2 MiB of JSONL. Ordinary nonzero check exits are violations even if a tool reports an internal dependency problem. Failures to launch, signal death, failed doctor probes and timeouts are execution errors. Inspect diagnostics for the underlying cause. A skipped or incomplete result can never produce a pass.

JSON records include the CLI version, Go version used to build it, effective timeout and individual outcomes. Check entries carry names, command vectors and observed exit codes when available, elapsed milliseconds and truncation indicators where relevant. Skips carry no command observation. Raw failed-tool diagnostics are quoted on stderr except in CI mode. Never publish unreviewed diagnostics. The [report schema](../schemas/result-v1.json) validates shape only. Local output has no authenticated source binding or authorization semantics.

## Reproduce the acceptance checks

Run the [development commands](../README.md#development) and inspect specific cases with the following commands.

```sh
go test -count=1 -v ./acceptance
go test -race -count=1 -run '^TestRaceDetector$' -v ./internal/cli
go test -count=1 -run 'Test(ProcessGroup|Environment|BoundedOutput)' -v ./internal/runner
```

| Scenario | Required observation | Test |
| --- | --- | --- |
| Existing policy, symlink, conflicting creators | No overwrite or linked write, one successful creator | TestPhase1/P1-001, TestInitConcurrent, TestRejectSpecialFiles |
| Invalid or weaker configuration | Reject before tool execution | TestPhase1/P1-002, TestPolicy |
| Missing root inputs or tool | Input or execution error and no verification success | TestPhase1/P1-003, P1-005 |
| Wrong total, formatting drift, compilation error, invalid printf | Fail the specific check | TestPhase1/P1-004 |
| Single main package | No binary creation or replacement and no VCS dependency | TestSingleMain |
| Skipped or inconsistent observation | Never pass | TestSummary, TestFailClosed |
| Data race | Regular checks pass, race fails with the detector's diagnostic | TestRaceDetector under the race build tag |
| Timeout, interrupt, lingering child, large output | Bounded exit, recorded non-pass, no delayed child marker and bounded retained text | TestPhase1/P1-005, TestProcessGroup, TestBoundedOutput |
| Format, version and diagnostics | Valid single-object output, no raw tool text in JSON | TestPhase1/P1-006, TestDiagnosticSeparation |
| Inherited dummy secret and argument expansion | Variable absent and argument received literally | TestEnvironment |

The [registry](../.sdlc/requirements.json) maps IDs to criteria and test references. Status is a manual record of observations at the linked snapshot. The CLI does not evaluate the registry. Keep mapped criteria, actually exercised behavior and code statement coverage separate. Verify test sensitivity with known-wrong cases, independent review, targeted mutations and sampled human audits. Two agents can share a misconception.

## Downstream lifecycle

Run `go test -count=1 -v ./e2e/...` on Linux or macOS with Go 1.27, Git, cgo and a supported C compiler. Both direct CI test commands already include this package through `./...`. The suite always exercises the real race detector, including in a normal test run.

The [test harness](../e2e/helpers_test.go) builds one executable per suite invocation. It starts each project with `git init` and `go mod init` in a temporary path containing a space. It creates a small executable and a test, uses a private home and local Git identity, and runs the binary with separate stdout and stderr. The harness checks the JSON envelope, process exit, ordered check statuses and skipped work. It imports only the Go standard library.

| Test | Observable result |
| --- | --- |
| [Onboarding](../e2e/onboard_test.go) | Setup asks for consent, preserves existing policy, and probes the real Go tools. |
| [Repository skills](../e2e/skills_test.go) | Installation requires separate consent. Repeated setup preserves edits, update restores missing templates, linked paths fail and both sample branches match the CLI bundle. |
| [Fresh repository](../e2e/lifecycle_test.go) | Version, initialization, doctor and verification succeed. The application prints 375. Changing multiplication to addition fails the unit check with 128 versus 375. Restoring the calculation passes the unchanged test. |
| [Bundled sample](../e2e/sample_test.go) | Each [script invocation](../scripts/sample-repo.sh) creates a separate clean Git repository. Verification passes on `main`, fails the pricing assertion on `broken` and passes again after switching back. |
| [Tool and policy failures](../e2e/failures_test.go) | Healthy projects reject formatting drift, compilation and vet defects, a data race, malformed or weakened policy and missing tools. Reinitialization preserves a customized policy. |
| [Cancellation](../e2e/cancellation_test.go) | A real Go test holds a file lock while sleeping. After timeout or interrupt, the expected exit and unit check status appear and the harness can reacquire the lock. This checks that the test child stopped. |
| [Go telemetry](../e2e/telemetry_test.go) | A downstream test observes `go env GOTELEMETRY` reporting `off`. Verification and doctor leave their temporary directory empty and the operator's home unchanged. |
| [Integrity](../e2e/integrity_test.go) | Repeated passes on a clean tree and repeated failures on a modified tree preserve the path inventory, modes, file digests and Git status, including an existing executable. Git's own metadata directory is excluded. |

These checks exercise controlled sample programs. The verifier cannot prevent arbitrary downstream tests from writing files or accessing resources available to their user.

### Check Codex skill discovery

The default tests validate the bundled metadata and template links. For an additional [discovery check](../e2e/skills_codex_test.go), use a trusted Codex CLI on PATH in an offline environment. This was tested on macOS with Codex CLI 0.174.0. The test uses an empty home, installs the skills into a disposable Git repository and asks the local app server for `skills/list` over standard input and output. It requires all three skills to be enabled at the expected repository paths with their display names, descriptions and prompts. It sends no model request.

```sh
go test -count=1 -tags=codexskills -run '^TestCodexSkillDiscovery$' ./e2e
```

## Workflow scenarios on Linux

Run `go test -count=1 -run '^TestWorkflow' -v ./e2e`. The [workflow suite](../e2e/workflow_test.go) limits PATH to Git, Go, gofmt and a local Codex double. It counts dispatches across CLI processes, checks workspace exclusions, and makes both correct and incorrect proposals. Real Go checks must reject the wrong calculation. A passing candidate must end at `AWAITING_APPROVAL`. [Additional cases](../e2e/recovery_test.go) kill a running CLI, cancel a turn, advance Git HEAD, mutate snapshots, consume budgets and repair the failed candidate.

Run `go test -race -count=1 ./internal/workflow ./internal/workspace ./internal/agent/...` for journal corruption, invalid transitions, slot contention, usage accounting, input boundaries and backend protocol handling. These tests cannot establish live model behavior, network isolation or authenticated evidence.

## Independent acceptance gates

For a bug fix, run the protected test on the original revision first. Confirm the expected assertion and then require a pass on the candidate. For a feature, demonstrate that missing behavior is detected where practical. For refactoring, require equivalent behavior on both revisions. Record impossible baselines with a reason and a separately approved exception. Compilation failures and broken environments cannot demonstrate behavioral detection.

The [independent suite](independent-verification.md), [governance controls](governance.md) and [local record](development-log/2026-12-13-gates.md) cover these checks for pure Go commands and controlled projects. The current baseline policy blocks unavailable observations. No automatic exemption is supported. A trusted executor must establish each result from observed effects and bind it to the exact source, suite, policy and tools. Fail closed on mismatches or missing prerequisites. Preserve protected evidence for replay and inspect residual risk before authorizing acceptance.
