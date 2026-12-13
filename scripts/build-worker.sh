#!/usr/bin/env bash
# Build without a base image, network access, host caches or a project mount.
set -euo pipefail
umask 077
cd "$(git rev-parse --show-toplevel)"
export GOWORK=off GOTOOLCHAIN=local GOENV=off GOPROXY=off CGO_ENABLED=0
[[ $(go env GOVERSION) == go1.27.5 && $(go env GOOS) == linux ]]
stage=$(mktemp -d)
trap 'rm -rf -- "$stage"' EXIT
mkdir -p "$stage/context/go"
goroot=$(go env GOROOT)
for item in bin pkg src lib go.env VERSION LICENSE PATENTS; do
  cp -R "$goroot/$item" "$stage/context/go/"
done
go build -mod=readonly -buildvcs=false -trimpath -o "$stage/context/sdlc-worker" ./cmd/sdlc-worker
cp worker/Dockerfile "$stage/context/"
chmod -R a+rX "$stage/context"
docker build --network=none --build-arg SOURCE_DATE_EPOCH=0 --iidfile "$stage/id" "$stage/context" >&2
docker image inspect --format '{{.Id}}' "$(cat "$stage/id")"
