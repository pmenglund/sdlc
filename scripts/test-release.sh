#!/usr/bin/env bash
# Offline packaging and rejection checks on Linux amd64.
set -euo pipefail
umask 077
[[ $(go env GOHOSTARCH) == amd64 ]]
root=$(git rev-parse --show-toplevel)
cd "$root"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
version=v0.1.0-rc.1
expect_failure() {
  if "$@" > /dev/null 2>&1; then
    echo "unexpected success for $1" >&2
    exit 1
  fi
}
expect_failure scripts/release.sh '../invalid' "$scratch/unsafe"
scripts/release.sh "$version" "$scratch/dist"
expect_failure scripts/release.sh "$version" "$scratch/dist"
scripts/release.sh "$version" "$scratch/again"
diff -r "$scratch/dist" "$scratch/again"
scripts/verify-distribution.sh "$version" "$(git rev-parse HEAD)" "$scratch/dist" offline-rc
expect_failure scripts/verify-distribution.sh "$version" 0000000000000000000000000000000000000000 "$scratch/dist" offline-rc
expect_failure scripts/verify-distribution.sh v0.1.0 "$(git rev-parse HEAD)" "$scratch/dist" offline-rc
for arch in amd64 arm64; do
  archive="$scratch/dist/sdlc-$version-linux-$arch.tar.gz"
  [[ $(tar -tzf "$archive") == $'LICENSE\nsdlc' ]]
  mkdir "$scratch/$arch"
  tar -xzf "$archive" -C "$scratch/$arch"
  file="$scratch/$arch/sdlc"
  [[ $(sha256sum "$file" | cut -d' ' -f1) == $(jq -r --arg arch "$arch" '.binary_sha256[$arch]' "$scratch/dist/build.json") ]]
  go version -m "$file" | grep -F "GOARCH=$arch"
done
export SDLC_TRIAL_BINARY="$scratch/amd64/sdlc" SDLC_TRIAL_REPORT="$scratch/fixture.json"
go test -count=1 -tags=trials -run '^Test(OfflineTrials|TrialAdmission)$' ./e2e
scripts/check-trials.sh "$scratch/fixture.json" "$scratch/dist/build.json" fixture
expect_failure scripts/check-trials.sh "$scratch/fixture.json" "$scratch/dist/build.json" codex
jq 'del(.trials[2])' "$scratch/fixture.json" > "$scratch/missing.json"
expect_failure scripts/check-trials.sh "$scratch/missing.json" "$scratch/dist/build.json" fixture
jq '.binary_sha256.amd64="invalid"' "$scratch/dist/build.json" > "$scratch/wrong.json"
expect_failure scripts/check-trials.sh "$scratch/fixture.json" "$scratch/wrong.json" fixture
cd "$scratch/again"
printf x >> "sdlc-$version-linux-arm64.tar.gz"
expect_failure sha256sum --strict --check SHA256SUMS
