#!/usr/bin/env bash
# Build reproducible archives. Publishing is a separate protected job.
set -euo pipefail
umask 077
export LC_ALL=C GOTOOLCHAIN=local GOWORK=off GOENV=off GOFLAGS= CGO_ENABLED=0 GOOS=linux
export GOAMD64=v1 GOARM64=v8.0
version=$1
out=$2
if [[ ! $version =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-rc\.[1-9][0-9]*)?$ ]]; then
  echo 'Expected vMAJOR.MINOR.PATCH with optional -rc.N' >&2
  exit 2
fi
[[ $(go env GOVERSION) == go1.27.5 && $(go env GOHOSTOS) == linux ]]
[[ "$out" == /* && ! -e "$out" && ! -L "$out" && -d $(dirname "$out") ]]
[[ $(git rev-parse --show-toplevel) == "$PWD" ]]
commit=$(git rev-parse --verify HEAD)
dirty=false
changes=$(git status --porcelain=v1 --untracked-files=all)
if [[ -n "$changes" ]]; then
  dirty=true
  [[ "$version" == *-rc.* ]] || { echo 'Stable builds require a clean revision' >&2; exit 1; }
fi
go mod verify
scratch=$(mktemp -d "$(dirname "$out")/.release-XXXXXXXX")
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch/dist" "$scratch/files"
install -m 0644 LICENSE "$scratch/files/LICENSE"
for arch in amd64 arm64; do
  GOARCH="$arch" go build -mod=readonly -buildvcs=false -trimpath \
    -ldflags="-s -w -X github.com/pmenglund/sdlc/internal/cli.releaseVersion=$version" \
    -o "$scratch/files/sdlc" ./cmd/sdlc
  chmod 0755 "$scratch/files/sdlc"
  if [[ $(go env GOHOSTARCH) == "$arch" ]]; then
    "$scratch/files/sdlc" version --format=json | jq -e --arg v "$version" \
      '.version == $v and .built_with == "go1.27.5" and .status == "passed"' >/dev/null
  fi
  sha256sum "$scratch/files/sdlc" | awk -v a="$arch" '{print a, $1}' >> "$scratch/hashes"
  tar --format=ustar --owner=0 --group=0 --numeric-owner --mtime=@0 \
    -C "$scratch/files" -cf - LICENSE sdlc | gzip -n -9 > "$scratch/dist/sdlc-$version-linux-$arch.tar.gz"
done
cd "$scratch/dist"
jq -Rn --arg v "$version" --arg rev "$commit" --argjson dirty "$dirty" \
  '{version:$v,source_revision:$rev,dirty:$dirty,go:"go1.27.5",os:"linux",cgo:false,
    binary_sha256:([inputs | split(" ") | {(.[0]):.[1]}] | add)}' \
  < "$scratch/hashes" > build.json
sha256sum build.json *.tar.gz > SHA256SUMS
sha256sum --strict --check SHA256SUMS
mv -T --no-clobber "$scratch/dist" "$out"
[[ ! -d "$scratch/dist" ]]
echo "Built $out"
