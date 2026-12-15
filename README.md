# sdlc

A verification CLI for Go projects. Run the same required checks locally and in CI, see which check failed, and distinguish a failed test from a tool that never ran.

An optional [local workflow](docs/workflow.md) can run a bounded Codex implementation turn in a separate candidate directory, verify its changes and stop for review. [Independent checks](docs/independent-verification.md) compare committed Go CLI behavior against external examples. A separate [governance gate](docs/governance.md) verifies signed decisions and can fast-forward an explicitly authorized bare repository.

Try the [disposable sample repository](#try-a-passing-and-failing-example) or start with `sdlc onboard` in your own Go module. The [operator guide](docs/phase-7.md) covers offline Docker checks, workflow inspection, GitHub pull requests, live qualification and release verification.

**Use trusted code or a disposable, isolated worker.** Go tests can execute arbitrary code as your user. Read [SECURITY.md](SECURITY.md) before checking a third-party project.

## Build and install

Build from source on **macOS or Linux** with **Go 1.27**, `go` and `gofmt` on PATH, and writable build and module caches. Linux CI pins Go 1.27.5. This repository enables the race detector, which requires a supported architecture, cgo and a C compiler. On macOS, install the Xcode Command Line Tools for Clang and Git.

Both platforms support `onboard`, `init`, [`skills`](#install-repository-skills), `doctor`, `verify` (including `--ci`) and `version`. Go checks target the host OS, so run them on both hosts for projects with platform-specific code. All other commands and release packages currently require Linux.

The build uses pinned [wazero](go.mod) for capability-limited WebAssembly execution. Tests require Git. No Codex login is needed for verification or the default and offline test suites. Live implementation turns require a compatible Codex CLI.

From the repository root, build the development binary and put it on PATH for this shell.

```sh
go mod download
go mod verify
go build -trimpath -buildvcs=false -o bin/sdlc ./cmd/sdlc
export PATH="$PWD/bin:$PATH"
sdlc version
```

For a persistent local installation, run `go install ./cmd/sdlc` and put `go env GOBIN`'s directory on PATH (by default `$(go env GOPATH)/bin`). A build with embedded Go module version information reports that version, including a VCS pseudo-version for some local builds. The unstamped development build reports `0.1.0-dev`. No stable release has been published by this project. See the [release guide](docs/phase-6.md#release-packaging) for reproducible packaging, installation and provenance checks.

## Verify a module

Run from the directory containing the project's `go.mod`. Initialize once per project. This repository already includes [its configuration](.sdlc/config.json).

```sh
sdlc init
sdlc doctor
sdlc verify
sdlc verify --ci > verification.json
```

| Command | Behavior |
| --- | --- |
| `onboard` | Confirm setup, preserve existing policy, check the Go tools and offer repository skills. Use `--yes` for unattended setup or `--yes --skills` to include skills. |
| `worker` (Linux only) | Run required native checks in a network-disabled container from a clean, tracked revision using `--image sha256:…`. |
| `init` | Create `.sdlc/config.json` exclusively. Add `--skills` to install repository skills. An existing policy stops initialization with exit 2. |
| `skills install`, `skills update` | Install missing authoring files or refresh unmodified versions in `.agents/skills/`. |
| `doctor` | Validate configuration and root module file, run `go version`, probe `gofmt` on empty input and check cgo when race is required. |
| `verify` | Run formatting, build, vet, uncached unit tests and any configured race check. Stop at the first non-pass and mark the rest skipped. |
| `version` | Print the binary version and build toolchain. |

All commands take `--format text` (default) or `--format json` after the command. For example, `sdlc doctor --format json` emits one [schema v1](schemas/result-v1.json) object to stdout. Diagnostics go to stderr. `verify --ci` selects JSON and suppresses captured child text. Inspect the exit status even if the report looks valid.

| Exit | Meaning |
| --- | --- |
| 0 | Command succeeded. For verification, every required check passed. |
| 1 | Check violation, including a nonempty formatting list or a nonzero verification tool exit, or an exhausted workflow budget. |
| 2 | Invalid usage, invalid or missing project inputs, initialization conflict, busy workflow or invalid workflow operation. |
| 3 | Execution error, failed probe, unavailable tool, check timeout, blocked workflow or report write failure. |
| 4 | Candidate checks passed and independent review is pending. |
| 130 | Active check or workflow cancelled. |

## Install repository skills

Run `sdlc init --skills` when setting up a new project. For a project with an existing policy, run `sdlc skills install` from the project root. Both commands use files embedded in the binary. Installation works offline on macOS and Linux without a Codex login.

The [bundle](internal/skills/bundle/) includes a `SKILL.md`, a Markdown template and Codex metadata for each skill. Review and commit the installed directories under `.agents/skills/` to share them with contributors. Installation leaves your personal skills and project documents alone.

| In Codex | Result |
| --- | --- |
| `$sdlc-intent` | Clarify the problem and draft `INTENT.md`. |
| `$sdlc-spec` | Turn accepted intent into a reviewable `SPEC.md` with testable criteria. |
| `$sdlc-plan` | Turn an accepted specification into `PLAN.md` with implementation and validation steps. |

After upgrading the CLI, run `sdlc skills update` and review the Git diff. The command restores missing bundle files and refreshes only files matching a known version for that path. It lists the local edits it preserved. Changes to unrelated files are outside its scope. Use `sdlc skills update --format json` for the same report in JSON.

If installation fails after creating the policy, fix the reported path or permission problem and rerun `sdlc skills install`. Repeating installation fills gaps and leaves existing files untouched.

## Run a workflow

Use an isolated Linux worker with Git, a trusted toolchain and a clean checkout. Commit the project configuration and a small, specific task in `INTENT.md` first. The existing suite must pass on that revision. The [sample repository](#try-a-passing-and-failing-example) includes both inputs on `main`.

`sdlc plan` reads one committed task file (`INTENT.md` by default, or `--intent path`) and records [workflow state](docs/workflow.md#inputs-and-candidate) outside the checkout. For example, use `--intent PLAN.md` to select a committed implementation plan. The editable candidate excludes `.agents/`. Authoring skills confer no verification or approval rights.

```sh
sdlc plan --id pricing-1 --max-attempts 2 --timeout 20m
sdlc run --id pricing-1 --step
sdlc inspect --id pricing-1 --format json
```

To isolate native workflow checks, pass `--worker-image "$image"` when planning. The image must already exist on the trusted coordinator. See [worker setup](docs/phase-7.md#native-verification-worker).

This stops after the baseline with `IMPLEMENTING` and zero attempts. To continue, provision a dedicated, restricted Codex installation for the worker. Set `CODEX_HOME` to its absolute, writable, preauthenticated directory. The runner uses a fresh `HOME` and does not forward API key variables. Never expose personal or privileged credentials to generated code. Review the [operating boundary](SECURITY.md) first.

```sh
sdlc resume --id pricing-1
sdlc status --id pricing-1
```

`run` without `--step` proceeds directly from the baseline into Codex. A passing candidate stops at `AWAITING_APPROVAL` with exit 4. Inspect the candidate path and event history. No changes are applied to the checkout. `sdlc cancel --id pricing-1` stops unfinished work from another terminal. `status` and `cancel` return 0 when the requested operation succeeds.

The default backend version is `0.172.0-alpha.2`. The [validation suite](docs/phase-6.md) exercises the same five tasks with a local test double or an explicitly enabled live worker. A [live readiness check](docs/development-log/2026-12-13-phase-2.md) was blocked by HTTP 403. See [workflow limits and recovery](docs/workflow.md) and `sdlc plan --help` before using the adapter.

## Check and review a candidate

| Commands | Purpose |
| --- | --- |
| `inspect` | Show a read-only summary and next action without exposing private paths. |
| `pr-open`, `pr-status`, `pr-merge` | [Open and review a GitHub pull request](docs/phase-7.md#github-pull-requests) under a pinned external policy. Branch upload and hosted merge require explicit actions. |
| `export` | [Assemble a verified snapshot](docs/phase-6.md#review-a-candidate) into a new private directory for review. |
| `benchmark` | [Aggregate stopped workflows](docs/metrics.md#benchmark-a-cohort) with signed acceptance, failure counts, retries and costs. |
| `generate`, `check` | [Generate black-box cases](docs/independent-verification.md) from an external specification and check original and candidate commits. Pure Go commands targeting WASI are supported. |
| `architecture`, `risk` | Inspect module import boundaries and the actual changed files. |
| `evidence`, `endorse`, `accept`, `merge` | [Collect and reproduce evidence](docs/governance.md), verify distinct authority signatures and optionally advance a protected local bare repository. Merge is disabled by default. |
| `report`, `replay`, `audit`, `compare` | [Export OTLP traces and compare matched trials](docs/metrics.md) with costs, retries, quality thresholds and sampled review. |

See `sdlc <command> --help` for options. Use absolute paths in private directories outside the checkout for external artifacts. A protected coordinator must independently select the binary, policy pins and keys. No remote CI settings or protected branches are configured by installing this tool.

## Try a passing and failing example

From this checkout on macOS or Linux, run the [sample script](scripts/sample-repo.sh) with Bash and Git 2.28 or later. Each run prints the path to a new private Git repository under `TMPDIR` (default `/tmp`). It has no remote and already includes the Go module, tests, `.sdlc/config.json` and all three [repository skills](#install-repository-skills).

```sh
sample=$(./scripts/sample-repo.sh) && cd "$sample"
```

In the sample, with [`sdlc` on PATH](#build-and-install), try both branches.

```sh
sdlc doctor
sdlc verify           # main passes all four checks
git switch broken
sdlc verify           # unit fails with exit 1
git diff broken main -- total.go
git switch main
sdlc verify --ci      # passing JSON report
```

The same test expects three items at 125 cents to cost 375 cents. On `broken`, the code adds the inputs and returns 128. Only `total.go` changes between branches. For a follow-up exercise, try the bulk discount in the sample's `INTENT.md`. When finished, leave the directory and delete the temporary repository.

## Project configuration

```json
{
  "version": 1,
  "required": ["formatting", "build", "vet", "unit"],
  "timeout_seconds": 120
}
```

Append `"race"` to require `go test -race -count=1 ./...`. The four core names and their order are fixed. Set a per-check timeout of 1–3600 whole seconds. The [configuration schema](schemas/config-v1.json) describes the shape. The loader additionally enforces one UTF-8 JSON object of at most 16 KiB, unique exact field names and integer literals without fractions or exponents.

Go module fetching and workspace discovery are disabled during checks. Vendor dependencies or populate the module cache beforehand in a controlled environment. Supply trusted absolute PATH entries. The runner uses its own Go flags and temporary home. See [verification semantics](docs/verification.md) for scope and limitations.

## Development

```sh
gofmt -l .                 # expect no output
go mod tidy -diff
go mod verify
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build -trimpath -buildvcs=false -o bin/sdlc ./cmd/sdlc
bin/sdlc doctor
bin/sdlc verify --ci
```

[Baseline CI](.github/workflows/verify.yml) runs direct Go checks on Linux before exercising the candidate. The same commands run locally on [macOS](docs/development-log/2026-12-12-macos.md). [Black-box tests](acceptance/) invoke a real executable against disposable projects. A passing self-check is a local observation only.

### End-to-end tests

With Git and the race-detector prerequisites installed, run the [downstream suite](e2e/) separately or as part of `go test -count=1 ./...`. Both hosts exercise onboarding and the local verification lifecycle.

```sh
go test -count=1 -v ./e2e/...
go test -count=1 -v -run '^TestFreshRepositoryLifecycle$' ./e2e
go test -count=1 -v -run '^TestSampleRepository' ./e2e
go test -count=1 -v -run '^TestSkills' ./e2e

# Linux only
go test -count=1 -v -run '^TestWorkflow' ./e2e
go test -count=1 -v -run '^Test(Gate|TrustedDecision|Experiment)' ./e2e
go test -count=1 -v -run '^TestPhase[67]Contract' ./e2e
go test -count=1 -tags=trials -run '^Test(OfflineTrials|TrialAdmission)$' ./e2e
```

The suite builds `sdlc` once, creates local Git repositories and Go modules from scratch, and checks the public command contracts. The additional [worker and live trial procedures](docs/phase-7.md) describe checks requiring specific infrastructure. It verifies the sample application, introduces a calculation error, checks the specific failure and verifies the repair in the same repository. Additional cases cover tool and policy failures, process cleanup and [worktree integrity](docs/verification.md#downstream-lifecycle). Workflow cases use a local Codex test double with real Git, Go checks and process interruptions. No installed `sdlc`, Git identity, live model or remote repository is needed.

- [Phase 7 observations](docs/development-log/2026-12-13-phase-7.md) · [Phase 6 observations](docs/development-log/2026-12-13-phase-6.md) · [Phases 3–5 observations](docs/development-log/2026-12-13-gates.md) · [Phase 2 observations](docs/development-log/2026-12-13-phase-2.md) · [Phase 1 report](docs/development-log/phase-1-status.md) · [Requirements](.sdlc/requirements.json) · [Contributor instructions](AGENTS.md) · [Changelog](CHANGELOG.md)
- [Architecture](docs/architecture.md) · [Decisions](docs/adr/) · [Threat model](docs/threat-model.md) · [Workflow](docs/workflow.md)
- [Agent roles](docs/agent-roles.md) · [Metrics](docs/metrics.md) · [Research](docs/research.md) · [Development log](docs/development-log/)

[MIT license](LICENSE)
