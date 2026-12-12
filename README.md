# sdlc

A verification CLI for Go projects. Run the same required checks locally and in CI, see which check failed, and distinguish a failed test from a tool that never ran.

This is the first working increment of a [Codex-first development lifecycle](intent.md). The current binary runs deterministic checks. Agent execution, independent acceptance decisions and merge authorization are [future work](ROADMAP.md).

**Use trusted code or a disposable, isolated worker.** Go tests can execute arbitrary code as your user. Read [SECURITY.md](SECURITY.md) before checking a third-party project.

## Build and install

Use Linux, **Go 1.27** with `go` and `gofmt` on PATH, and writable build and module caches. CI pins Go 1.27.5. This repository also enables the race detector, which requires a supported architecture, cgo and a C compiler. No third-party Go modules or Codex login are needed.

From the repository root, build the development binary and put it on PATH for this shell.

```sh
go build -trimpath -buildvcs=false -o bin/sdlc ./cmd/sdlc
export PATH="$PWD/bin:$PATH"
sdlc version
```

For a persistent local installation, run `go install ./cmd/sdlc` and put `go env GOBIN`'s directory on PATH (by default `$(go env GOPATH)/bin`). A build with embedded Go module version information reports that version, including a VCS pseudo-version for some local builds. The unstamped development build reports `0.1.0-dev`. No stable release has been published by this project.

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
| `init` | Create `.sdlc/config.json` exclusively. An existing file is preserved and the command returns 2. |
| `doctor` | Validate configuration and root module file, run `go version`, probe `gofmt` on empty input and check cgo when race is required. |
| `verify` | Run formatting, build, vet, uncached unit tests and any configured race check. Stop at the first non-pass and mark the rest skipped. |
| `version` | Print the binary version and build toolchain. |

All four take `--format text` (default) or `--format json` after the command. For example, `sdlc doctor --format json` emits one [schema v1](schemas/result-v1.json) object to stdout. Diagnostics go to stderr. `verify --ci` selects JSON and suppresses captured child text. Inspect the exit status even if the report looks valid.

| Exit | Meaning |
| --- | --- |
| 0 | Command succeeded. For verification, every required check passed. |
| 1 | Check violation, including a nonempty formatting list or a nonzero verification tool exit. |
| 2 | Invalid usage, invalid or missing project inputs, or initialization conflict/error. |
| 3 | Execution error, failed probe, unavailable tool, timeout or report write failure. |
| 130 | Active check cancelled by interrupt or termination signal. |

## Try a passing and failing example

From this checkout with `sdlc` on PATH, copy the two standalone fixtures to a disposable directory. The first command should pass. The second should report a unit test failure and exit 1.

```sh
demo=$(mktemp -d)
cp -R testdata/pricing testdata/wrong-total "$demo/"
(cd "$demo/pricing" && sdlc init && sdlc verify)
(cd "$demo/wrong-total" && sdlc init && sdlc verify)
```

Both examples compile. The same independent test expects three items at 125 cents to cost 375 cents. The defective implementation adds the inputs and returns 128.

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
go build ./...
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
go build -trimpath -buildvcs=false -o bin/sdlc ./cmd/sdlc
bin/sdlc doctor
bin/sdlc verify --ci
```

[Baseline CI](.github/workflows/verify.yml) runs direct Go checks before exercising the candidate. A thin entry point delegates to the CLI, strict configuration loader, verification engine and Linux process runner. [Black-box tests](acceptance/) invoke a real executable against disposable projects. A passing self-check is a local observation only.

### End-to-end tests

With Git and the Linux race-detector prerequisites installed, run the [downstream suite](e2e/) separately or as part of `go test -count=1 ./...`.

```sh
go test -count=1 -v ./e2e/...
go test -count=1 -v -run '^TestFreshRepositoryLifecycle$' ./e2e
```

The suite builds `sdlc` once, creates local Git repositories and Go modules from scratch, and exercises all four commands. It verifies the sample application, introduces a calculation error, checks the specific failure and verifies the repair in the same repository. Additional cases cover tool and policy failures, process cleanup and [worktree integrity](docs/verification.md#downstream-lifecycle). No installed `sdlc`, Git identity or remote repository is needed.

- [Phase 1 report](docs/development-log/phase-1-status.md) · [Requirements](.sdlc/requirements.json) · [Contributor instructions](AGENTS.md) · [Changelog](CHANGELOG.md)
- [Architecture](docs/architecture.md) · [Decisions](docs/adr/) · [Threat model](docs/threat-model.md) · [Workflow](docs/workflow.md)
- [Agent roles](docs/agent-roles.md) · [Metrics](docs/metrics.md) · [Research](docs/research.md) · [Development log](docs/development-log/)

[MIT license](LICENSE)
