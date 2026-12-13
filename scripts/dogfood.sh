#!/usr/bin/env bash
# Run from an isolated checkout. Tests execute native code.
set -euo pipefail
umask 077
base=bd46f8fdeb45613130c69634162fc579e58f2a43
root=$(git rev-parse --show-toplevel)
cd "$root"
export GOWORK=off GOTOOLCHAIN=local GOPROXY=off
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch/source"
git archive "$base" | tar -xf - -C "$scratch/source"
(
  cd "$scratch/source"
  go build -mod=readonly -buildvcs=false -trimpath -o "$scratch/sdlc" ./cmd/sdlc
)
sha256sum "$scratch/sdlc" >&2
cat > "$scratch/rules.json" <<'RULES'
{"version":1,"rules":[{"package":"internal/workflow/...","forbid_imports":["internal/cli/...","internal/governance/..."]},{"package":"internal/proof/...","forbid_imports":["internal/cli/...","internal/workflow/..."]}]}
RULES
"$scratch/sdlc" doctor --format=json
"$scratch/sdlc" architecture --rules "$scratch/rules.json" --format=json
"$scratch/sdlc" verify --ci
