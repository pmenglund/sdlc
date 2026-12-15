# Phase 7 operator guide

This guide covers Linux with Go 1.27.5. Read [the security model](../SECURITY.md) before introducing unfamiliar code or service access. Normal development and CI require no live model call. Publishing, model usage and hosted GitHub writes are distinct actions.

## Set up and inspect a workflow

```sh
sdlc onboard
sdlc inspect --id feature-1 --state-dir "$state" --format=json
```

Run `onboard` from a Go module root. It asks before creating a default policy or checking the toolchain. Declining or closing this prompt returns 3 without changes. Existing policy bytes are preserved. Invalid policies fail.

After a successful preflight, a separate prompt offers the [repository skills](../README.md#install-repository-skills). Declining or closing this second prompt completes setup without skills. Both prompts go to stderr. For unattended use, `--yes` runs setup alone and `--yes --skills` also installs the bundle. Setup and skills work on macOS and Linux.

`inspect` reads the journal without advancing it. It reports the ID, state, number of attempts, last failed check when applicable, and a recommended next action. This is a read result. Exit 0 from inspection says nothing about acceptance. Use `status` privately for the complete journal. Keep the same state directory on subsequent commands.

| Observation | Action |
| --- | --- |
| Initialized | Start with `run --step` to check the baseline. |
| Implementation or verification checkpoint | Use `resume --step` with the same approved tooling. Implementation may incur charges. |
| In flight or unknown outcome | Inspect the worker and reconcile any charges. Never duplicate a dispatch. |
| Authorization block | Resolve access with an administrator before a new plan. |
| Worker unavailable | Check the local image, resource limits and offline dependencies. |
| Pending review | Export the candidate and reproduce the independent decision. |

## Native verification worker

A trusted builder with Docker and a reviewed Linux Go 1.27.5 SDK can build the worker entirely offline after dependency download. The script stages only the Go distribution, Dockerfile and static helper. Record the resulting image ID, review the inputs and use that exact ID on the coordinator.

```sh
go mod download
go mod verify
image=$(scripts/build-worker.sh)
scripts/test-worker.sh "$image"
```

From the consuming project's clean committed root, supply the approved ID. Commit the policy and intent before planning. Set `state` to a private absolute directory outside the project.

```sh
sdlc worker --image "$image" --format=json
sdlc plan --id feature-1 --state-dir "$state" --worker-image "$image"
sdlc run --id feature-1 --state-dir "$state" --step
```

The standalone command snapshots tracked files at HEAD. The plan option pins the native baseline and candidate checks to that worker through retries, resume and replay. The original `verify` command remains a native host operation. An unavailable pinned worker blocks execution. No automatic host fallback occurs.

Each invocation sends bounded regular files over stdin. There is no host bind mount, Docker socket, service credential or shared cache inside the container. Docker runs with no network, a read-only root, UID/GID 65532, all capabilities dropped, no new privileges, two CPUs, 2 GiB memory, a 256-process limit and an executable 1.5 GiB temporary filesystem. The helper checks the source digest before and after verification. The coordinator validates the ordered checks, command arguments, status, exit codes and digest. An incomplete receipt cannot pass. The image ID must be local and in full `sha256:<64 lowercase hex digits>` form. Tags and registry pulls are disabled.

The supplied scratch image targets pure Go projects with standard library or vendored dependencies. It has no C compiler. A required cgo or race check needs a separately approved image supporting that toolchain. The checks remain mandatory. Source snapshots support up to 64 MiB and 20,000 entries. The worker isolates native checks. It does not make an untrusted test its own acceptance authority. The coordinator still runs Git, Go compilation for independent WASI observations and the selected agent launcher. Protect the coordinator, its daemon and the operator account separately.

## GitHub pull requests

Use the [external policy](governance.md) and pin its exact bytes outside the checkout. Add the following top-level object and configure `ci.github.repository`, `ci.github.branch`, `ci.github.job` and `ci.github.steps` for the candidate's successful **push** workflow. Use a branch such as `sdlc/feature-1`, unique to this change. The protected target is separate.

```json
"pull_requests": {"base_branch":"main","allow_merge":false}
```

An absent object disables hosted operations. The base and the task component of the source branch support 1–63 ASCII letters, digits, underscores and hyphens, starting with a letter or digit. The prefix `sdlc/` is required. Use exact 40-character commit IDs. The local bare repository policy is independent. To authorize a hosted merge, the external policy owner must explicitly set `allow_merge` to true before collecting approvals. Changing this value changes the policy pin and invalidates earlier evidence.

Use a dedicated short-lived `SDLC_GITHUB_TOKEN` on a trusted coordinator. Use read-only access for inspection, contents and PR write access for publication, Actions read access for CI verification, and access to read required status check protection for merging. Deny administrative bypass of branch protection. Keep credentials out of the test and implementation workers. Review the commit contents, message, author and destination before confirming any upload.

```bash
common=(--policy "$policy" --pin "$pin" --base "$base" --revision "$head")
sdlc pr-open "${common[@]}" --suite "$suite" --confirm "$head" --upload --format=json
sdlc pr-status "${common[@]}" --number "$number" --format=json
```

- `pr-open` reproduces the policy-bound measurements and requires one reviewed child commit directly on the protected base. By default the exact object must already be present on GitHub. The command creates the missing branch through the API. `--upload` can instead transfer a local commit into a new branch using a fresh bare staging repository and a missing-ref lease. Existing branches and open PRs must match exactly. No branch is rewritten. Reconcile partial writes before retrying.
- `pr-status` checks the PR's source and destination, rejects forks, drafts and stale revisions, and locates the latest matching push run. It verifies the active workflow, exact job and required steps. Pending returns 4, completed CI failure returns 1 and unavailable or inconsistent evidence returns 3. Read `pull_request.run_id` from the successful result.
- Collect and sign evidence with the existing [decision protocol](governance.md#decision-protocol). An operator must independently confirm the measurements. Include every signature required by the risk and policy. The example below assumes CI and a human are required.

```bash
sdlc pr-merge "${common[@]}" --number "$number" --run-id "$run" \
  --suite "$suite" --evidence "$evidence" --signature "$ci_sig" \
  --signature "$human_sig" --confirm "$head" --format=json
```

`pr-merge` reproduces signed evidence, requires the observed run to remain current, checks strict up-to-date protection for the required job, verifies GitHub's clean mergeability and rereads the base. It sends the expected head SHA with the merge request and requires an affirmative response with a commit ID. GitHub's merge endpoint only supports an atomic comparison of the head. The server must enforce strict base freshness and no bypass. A timeout after a write can leave an unknown remote outcome. Inspect GitHub directly before taking any further action.

## Benchmark and live qualification

The [control suite](phase-6.md#reproduce-the-trials) covers recovery, stops and protected verification. The separate benchmark uses three synthetic tasks with 13 independently specified examples. They cover stable case-insensitive customer ID deduplication, RFC3339 calendar rollover and malformed input, and CSV quoting, missing and empty columns. Each application is built from a fresh repository. Only the implementation file and task are staged for the backend.

```sh
private=$(mktemp -d)
SDLC_TRIAL_IMAGE="$image" SDLC_TRIAL_REPORT="$private/bench.json" \
  go test -count=1 -tags=trials -timeout=18m -run '^TestRepresentativeTrials$' ./e2e
jq '.totals' "$private/bench.json"
```

The report separates requested and executed counts, observed scenario passes, signed acceptance and requirement rates, retries, reported tokens, model and worker cost estimates, and nearest-rank p50 and p95 wall-clock seconds across executed scenarios. Workflows retain failed attempts. An incomplete run cannot qualify a release. The offline backend uses deterministic answers, usage and illustrative prices. Do not use these values to estimate model accuracy or savings. Sample sizes are too small for production latency objectives.

For **live** use, obtain explicit approval for the service destination, synthetic source and task content, workflow metadata, feedback, model and charges first. Provision an isolated, disposable Linux worker with Bubblewrap, Docker and a restricted network allowing only the approved service. Protect the host's system binaries and ensure its system directories contain no sensitive material. The sandbox inherits the operator's network policy. It isolates mounts, processes, user IDs, IPC and host identity. Only a staged task, output schema, approved executable, dedicated writable Codex home and required system files are made available. Never use a personal credential store. The approved CLI and login may access their own files. The operator must restrict credentials, model spend, service configuration and tools externally. The native verifier container never gets that login.

Use the exact stable version from a clean reviewed commit. On a dedicated trusted coordinator set the following variables outside the repository.

| Variable | Required value |
| --- | --- |
| `SDLC_LIVE` | `1` only after authorization |
| `SDLC_LIVE_CODEX` and `SDLC_LIVE_CODEX_SHA256` | Absolute native executable path and its independently approved SHA-256, version `0.172.0-alpha.2` |
| `SDLC_LIVE_CODEX_HOME` | Dedicated preauthenticated writable directory owned by the worker, mode 0700 |
| `SDLC_LIVE_MODEL` | Approved model name |
| `SDLC_USD_PER_MILLION` and `SDLC_USD_PER_HOUR` | Positive blended token and active worker price estimates |
| `SDLC_TRIAL_IMAGE` | Independently approved local verification image ID |
| `SDLC_APPROVED_SUMS_SHA256` | Independently approved digest of the stable `SHA256SUMS` file |

```sh
scripts/qualify-live.sh "$dist" "$private/new-live-run"
```

The script checks the source, release identity, worker and sandbox before invoking either suite. An unavailable user namespace blocks the sandbox. A denial stops the run. Retain the partial private report and resolve the authorization with the operator. Do not retry through an alternate route. Token limits are post-turn observations. Enforce hard spending limits at the provider.

## Release v0.1.0

Use a clean reviewed revision on protected main. Run `scripts/release.sh v0.1.0 "$dist"` twice with distinct new absolute directories and compare every byte. Reviewers check the exact archive checksums, actual service receipts and both live reports. Configure the protected release environment as described in [publication](phase-6.md#publication). Pin `APPROVED_LIVE_SHA256` to the controls report, `APPROVED_REPRESENTATIVE_SHA256` to the representative report, `APPROVED_CODEX_SHA256` to the CLI digest, and `APPROVED_WORKER_IMAGE` to the exact image ID. The remaining pins are `APPROVED_SUMS_SHA256` and `APPROVED_VERIFY_SHA256`. Each compact JSON report includes its final newline when hashed.

Only an authorized release operator should dispatch `Release` with the protected tag, successful Verify push run ID, and both reviewed one-line reports. Build provenance is issued by GitHub after the environment gate. For published packages, obtain the expected commit independently. Download the release assets and run the following from a trusted copy of the project.

```sh
scripts/verify-distribution.sh v0.1.0 "$expected_commit" "$download_directory"
```

The verifier checks GitHub attestations for all four assets against the repository, signing workflow, source ref and commit. It also validates manifest identity and binary and archive hashes. A modern GitHub CLI with attestation support is required. The optional `offline-rc` argument only accepts RC versions. It verifies integrity locally and cannot establish publisher identity.
