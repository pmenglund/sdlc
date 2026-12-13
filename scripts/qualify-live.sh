#!/usr/bin/env bash
# Run only after explicit service, payload and spending authorization.
set -euo pipefail
umask 077
[[ ${SDLC_LIVE:-} == 1 ]] || { echo 'Live trials require explicit consent' >&2; exit 3; }
[[ ${SDLC_TRIAL_IMAGE:-} =~ ^sha256:[a-f0-9]{64}$ && ${SDLC_LIVE_CODEX_SHA256:-} =~ ^[a-f0-9]{64}$ ]]
dist=$(realpath -e "$1")
out=$2
[[ $out == /* && ! -e "$out" && ! -L "$out" ]]
cd "$(git rev-parse --show-toplevel)"
[[ -z $(git status --porcelain=v1 --untracked-files=all) ]]
commit=$(git rev-parse HEAD)
version=v0.1.0
jq -e --arg rev "$commit" --arg v "$version" '.source_revision==$rev and .version==$v and .dirty==false' "$dist/build.json" >/dev/null
[[ ${SDLC_APPROVED_SUMS_SHA256:-} =~ ^[0-9a-f]{64}$ && $(sha256sum "$dist/SHA256SUMS" | cut -d' ' -f1) == "$SDLC_APPROVED_SUMS_SHA256" ]]
(cd "$dist" && sha256sum build.json "sdlc-$version-linux-amd64.tar.gz" "sdlc-$version-linux-arm64.tar.gz" | cmp SHA256SUMS -)
[[ $(docker image inspect --format '{{.Id}}' "$SDLC_TRIAL_IMAGE") == "$SDLC_TRIAL_IMAGE" ]]
scripts/test-codex-sandbox.sh
scripts/test-worker.sh "$SDLC_TRIAL_IMAGE"
mkdir -m 700 "$out"
tar -C "$out" -xzf "$dist/sdlc-$version-linux-amd64.tar.gz" sdlc
export SDLC_TRIAL_BINARY="$out/sdlc"
[[ $(sha256sum "$SDLC_TRIAL_BINARY" | cut -d' ' -f1) == $(jq -r .binary_sha256.amd64 "$dist/build.json") ]]
for suite in controls representative; do
  test_name=TestLiveTrials
  if [[ $suite == representative ]]; then test_name=TestLiveRepresentative; fi
  export SDLC_TRIAL_REPORT="$out/$suite.json"
  go test -count=1 -timeout=55m -tags=trials,live -run "^$test_name$" ./e2e
  scripts/check-trials.sh "$SDLC_TRIAL_REPORT" "$dist/build.json" codex "$suite"
done
sha256sum "$out/controls.json" "$out/representative.json"
