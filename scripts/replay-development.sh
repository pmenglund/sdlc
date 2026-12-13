#!/usr/bin/env bash
# Replay this development change through the full CLI in an expendable repo.
# The recorded implementation is local. This script never dispatches a model.
set -euo pipefail
umask 077
export GOTOOLCHAIN=local GOWORK=off GOPROXY=off
export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
unset CODEX_HOME
base=bd46f8fdeb45613130c69634162fc579e58f2a43
cd "$(git rev-parse --show-toplevel)"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
mkdir "$scratch"/{project,tools,inputs}
git archive "$base" | tar -xf - -C "$scratch/project"
go build -trimpath -buildvcs=false -o "$scratch/sdlc" ./cmd/sdlc
# Only application code and additional unit tests are in the implementation.
# Original tests, configuration and hosted CI are restored by the engine.
for file in cmd/sdlc-worker/main.go internal/worker/*.go \
  internal/cli/{adoption,cli,workflow,gates}.go internal/workflow/{engine,state}.go \
  internal/governance/{api,gate,github,pulls,pulls_test}.go internal/runner/publish.go \
  internal/verification/verification.go; do
  install -D -m 0600 "$file" "$scratch/inputs/$file"
done
# Replace the runner under its name in the pinned Linux baseline.
install -D -m 0600 internal/runner/runner.go "$scratch/inputs/internal/runner/runner_linux.go"
cat > "$scratch/tools/codex" <<'BACKEND'
#!/bin/sh
set -eu
if [ "$1" = "--version" ]; then
  echo "codex-cli 0.172.0-alpha.2"
  exit 0
fi
[ "$1" = exec ]
[ ! -e .sdlc ] && [ ! -e .github ] && [ ! -e e2e ] && [ ! -e .git ] || exit 1
/bin/cat >/dev/null
/bin/cp -R "$(dirname "$0")/../inputs/." .
echo '{"type":"thread.started","thread_id":"local-replay"}'
echo '{"type":"turn.started"}'
echo '{"type":"item.completed","item":{"type":"agent_message","text":"{\"status\":\"implemented\"}"}}'
echo '{"type":"turn.completed"}'
BACKEND
chmod 0700 "$scratch/tools/codex"
cd "$scratch/project"
export PATH="$scratch/tools:$PATH"
[[ $(command -v codex) == "$scratch/tools/codex" ]]
printf '%s\n' 'Implement offline worker execution, guarded GitHub pull requests and operator onboarding and inspection.' > task.md
git init -q
git add .
git -c user.name=Trial -c user.email=trial@example.invalid commit -qm "Baseline $base"
args=(--id development --state-dir "$scratch/state" --format=json)
tool="$scratch/sdlc"
"$tool" plan "${args[@]}" --intent task.md --max-attempts 1 --timeout 20m > "$scratch/plan"
code=0
"$tool" run "${args[@]}" > "$scratch/run" || code=$?
jq '{status, reason:.workflow.reason, attempts:.workflow.attempts, checks:[.workflow.events[].checks? // empty]}' "$scratch/run"
[[ $code == 4 ]]
"$tool" export "${args[@]}" --out "$scratch/export"
"$tool" benchmark --ids development --state-dir "$scratch/state" --format=json
while IFS= read -r file; do
  cmp "$scratch/inputs/$file" "$scratch/export/$file"
done < <(cd "$scratch/inputs" && find . -type f)
[[ -z $(git status --porcelain) ]]
