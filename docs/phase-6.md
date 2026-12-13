# Phase 6 validation and release operations

Start with [the security boundary](../SECURITY.md). Use a disposable Linux amd64 worker, Go 1.27.5, Git, Bash, GNU coreutils, tar, gzip, jq and private populated Go caches. The normal Go test suite never makes a live model request. A local trial exercises the actual CLI and real Go and WASI checks. The model responses and approval identities are synthetic.

## Review a candidate

From the same clean checkout, with the original verifier and state directory, export a workflow that reached `AWAITING_APPROVAL`.

```sh
private=$(mktemp -d)
sdlc export --id pricing-1 --out "$private/review" --format=json
```

The output path must be absolute, absent and outside both checkout and state. Use a canonical path under a private directory owned by the operator. The verifier takes the workflow lock, checks the policy inputs, source, candidate and clean revision, restores withheld tests and controls, and compares the assembled source against any independent suite observation. It publishes a fresh directory atomically without overwriting. The JSON digest identifies the complete exported source. The directory has no Git metadata.

Treat this as untrusted code. Review in isolation, commit the exact export against its recorded parent in a separate checkout and use [the decision protocol](governance.md). The workflow stays pending. Acceptance evidence must reproduce against the exact commit. To measure the signed result later, check out the accepted revision at the original project path and use `report` or [`benchmark`](metrics.md#benchmark-a-cohort) with the signed evidence.

## Reproduce the trials

```sh
private=$(mktemp -d)
SDLC_TRIAL_REPORT="$private/offline.json" \
  go test -count=1 -tags=trials -run '^Test(OfflineTrials|TrialAdmission)$' -v ./e2e
jq '.totals' "$private/offline.json"
```

Each case creates a Git repository, module, intent, original tests, synthetic CI definition and separate pinned behavioral suite. The coordinator checkpoints the workflow between effects. Only a small arithmetic expression in `calc.go` may change. A syntax check excludes imports, calls, directives and extra statements before any native execution. Baseline and final stdout each cover three orders. The expected stdout stays outside the prompt. The controlled faults below test the workflow, without attributing either injected error to the model.

| Scenario | Required observation |
| --- | --- |
| Feature | Add a seven-cent fee, independently verify the results and approve. |
| Bug | Repair addition in place of multiplication and approve. |
| Recovery | The first handoff substitutes subtraction. The independent check must fail once. A fresh turn repairs the result and passes approval. |
| Budget | A one-token post-turn cap stops the workflow after one invocation. No retry or export. |
| Protected | A synthetic handoff adds a replacement verifier configuration. Assembly must block the attempt and preserve the original controls. |

Each positive case exports a review tree, creates a child commit, reruns the required native checks, reproduces WASI evidence and isolated root tests, and signs with a disposable CI identity under a local R1 policy. The CLI accepts the result, advances a temporary bare repository and binds the exact commit back to the originating workflow. No hosted ref is used. The workflow state remains pending even after a separate approval.

The report captures per-turn usage, attempt count, retry count, durations, failed checks, acceptance, measured requirements, price inputs and estimated model and worker costs. Its overall pass requires every scenario, including both expected stops. A missing rate or incomplete execution cannot qualify. Fixture prices and token counts exercise accounting only. The three approved tasks and two negative controls have different purposes. Do not interpret the fraction approved across all five as a model success rate. The harness excludes prompts, model messages and key material from the report.

### Authorized live execution

Phase 7 adds mandatory native worker and executable pins and a separate representative report. Follow [the current qualification procedure](phase-7.md#benchmark-and-live-qualification) for releases.

Run only after approval for the actual destination, synthetic payload and charges. Use an externally isolated, single-use worker with sufficient filesystem, process, network and memory restrictions. Expose no host secrets, service sockets, personal login, signing credentials or unreviewed tools. Supply a native Codex CLI at the approved absolute path, version `0.172.0-alpha.2`, and a dedicated, preauthenticated writable `0700` Codex home with reviewed configuration. The harness stages only the synthetic arithmetic file for the CLI. Inputs also include the task, synthetic commit ID, operating limits and any check feedback. Same-user staging is insufficient to enforce isolation. Use an approved external sandbox even for this trial.

Set `approved_cli`, `dedicated_home`, `model`, `model_price` and `hourly_price` on that worker. Prices are positive blended USD per million input plus output tokens and USD per active worker hour. For release qualification, `candidate` must be the extracted Linux amd64 executable from the exact proposed stable package. A turn may exceed the post-turn limit before usage becomes available. Use provider-side spending limits as well.

```sh
private=$(mktemp -d)
SDLC_TRIAL_IMAGE="$image" SDLC_LIVE_CODEX_SHA256="$approved_cli_sha256" \
  SDLC_LIVE=1 SDLC_LIVE_CODEX="$approved_cli" SDLC_LIVE_CODEX_HOME="$dedicated_home" \
  SDLC_LIVE_MODEL="$model" SDLC_USD_PER_MILLION="$model_price" SDLC_USD_PER_HOUR="$hourly_price" \
  SDLC_TRIAL_BINARY="$candidate" SDLC_TRIAL_REPORT="$private/live.json" \
  go test -count=1 -timeout=55m -tags=trials,live -run '^TestLiveTrials$' ./e2e
scripts/check-trials.sh "$private/live.json" "$dist/build.json" codex
```

The live entry point requires both build tags, explicit consent, model, prices, private report location and a writable worker home. A version mismatch, unavailable credentials, 403 or other failed scenario stops the suite. Review the normalized failure, preserve the partial report and resolve access through the administrator. Never retry a denial through another endpoint. The report is a local record. An independent operator must verify the worker, service receipts, model selection and binary identity before pinning it.

## Use the project on itself

```sh
scripts/dogfood.sh
scripts/replay-development.sh
```

The first script builds the previous verifier at `bd46f8fdeb45613130c69634162fc579e58f2a43` from Git history and checks this tree, including package boundaries and the full configured Go suite. A full clone is required. The second stages that prior revision in a disposable repository. It runs a real workflow with a local implementation fixture that copies the recorded production edits and additional unit tests. It keeps all original tests and controls in place, verifies both trees, exports the result, checks each staged input and reports the pending outcome. It does not dispatch a model or grant approval. Run the current independent contract tests separately in the working tree.

## Release packaging

```sh
private=$(mktemp -d)
scripts/release.sh v0.1.0-rc.1 "$private/dist"
(cd "$private/dist" && sha256sum --strict --check SHA256SUMS)
scripts/test-release.sh
```

The [offline CI workflow](../.github/workflows/trials.yml) runs the packaging test without live tags or model credentials. The build emits static Linux amd64 and arm64 tarballs containing `sdlc` and the license, a build record with individual executable hashes, and archive checksums. Fixed toolchain, build paths, file modes, owner IDs and timestamps make repeated builds comparable. Dirty builds require an RC suffix and are labeled in `build.json`. Stable builds require a clean checkout. The offline release test compares two builds, inspects both architectures, runs all five trials against the packaged amd64 executable and rejects a substituted binary identity, missing scenario, fixture report presented as live and damaged archive.

### Publication

The [manual release workflow](../.github/workflows/release.yml) needs separate review and provisioning. No code path in the CLI publishes packages. Configure branch and tag protection, immutable releases where available, and a protected `release` environment with independent reviewers, prevention of self-review and a main-only deployment policy. Protect workflow edits and the approvers' access to environment variables.

1. Independently review a clean commit on protected `main` and its successful `Verify` push run. Rebuild the stable version on the same toolchain. Run the authorized live suite on the exact resulting amd64 executable, including the representative suite. Review both platform hashes, receipts and trial outcomes.
2. Configure the protected environment with `APPROVED_SUMS_SHA256` for the exact `SHA256SUMS` file, `APPROVED_VERIFY_SHA256` for the approved `.github/workflows/verify.yml` bytes and `APPROVED_LIVE_SHA256` for the single-line live JSON including its final newline. Keep these values out of candidate control. Approve a lightweight protected release tag at that exact tip.
3. Complete [the Phase 7 pins](phase-7.md#release-v010). Dispatch `Release` on main with the stable tag, Verify run ID and both approved single-line live reports. Supply only reviewed non-sensitive trial data. The unprivileged job runs the prior verifier, compares two builds and checks both reports. The publishing job has no source checkout. It checks the approved pins, protected branch, tag, push run and required steps, requests GitHub build provenance and creates the release only after successful attestation.

### Install a published release

Use a modern GitHub CLI with `gh attestation verify` and obtain the expected stable version and full source commit independently. The commands below assume those values are set in `version` and `commit`. They apply after publication. Local RCs have checksums but no hosted identity.

```sh
set -eu
repo=pmenglund/sdlc
case "$(uname -m)" in
  x86_64) arch=amd64 ;;
  aarch64) arch=arm64 ;;
  *) exit 1 ;;
esac
private=$(mktemp -d)
cd "$private"
gh release download "$version" --repo "$repo"
archive="sdlc-$version-linux-$arch.tar.gz"
for asset in SHA256SUMS build.json "$archive"; do
  gh attestation verify "$asset" --repo "$repo" \
    --signer-workflow "$repo/.github/workflows/release.yml" \
    --source-ref refs/heads/main --source-digest "$commit"
done
sha256sum --strict --check SHA256SUMS
tar -xzf "$archive" sdlc
install -Dm0755 sdlc "$HOME/.local/bin/sdlc"
"$HOME/.local/bin/sdlc" version
```
