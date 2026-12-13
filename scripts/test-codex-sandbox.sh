#!/usr/bin/env bash
# No real credentials, Codex process or service calls.
set -euo pipefail
sandbox="$(git rev-parse --show-toplevel)/worker/codex-sandbox.sh"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
export CODEX_HOME="$scratch/credentials"
mkdir -m 700 "$CODEX_HOME" "$scratch/turn"
export SDLC_HOST_CANARY=synthetic
printf '{}' > "$scratch/schema.json"
cat > "$scratch/probe" <<'PROBE'
#!/bin/sh
set -eu
[ "$CODEX_HOME" = /login ]
[ -z "${SDLC_HOST_CANARY-}" ]
[ ! -e /var/run/docker.sock ] && [ ! -e /workspace ] && [ ! -e /run/codex-docker ] || exit 10
if [ "$1" = --version ]; then echo synthetic; exit; fi
[ "$3" = /schema.json ] && [ -r "$3" ] && [ -e calc.go ] || exit 11
printf changed > calc.go
PROBE
chmod 0700 "$scratch/probe"
pin=$(sha256sum "$scratch/probe" | cut -d' ' -f1)
cd "$scratch/turn"
touch calc.go
"$sandbox" "$scratch/probe" "$pin" --version
"$sandbox" "$scratch/probe" "$pin" exec --output-schema "$scratch/schema.json"
[[ $(cat calc.go) == changed ]]
