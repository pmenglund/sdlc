#!/usr/bin/env bash
# Validate a complete observation against the exact distribution binary.
# A separate reviewer must authenticate its origin before promotion.
set -euo pipefail
report=$1
build=$2
mode=$3
suite=${4:-controls}
[[ "$suite" == controls || "$suite" == representative ]]
[[ "$mode" == fixture || "$mode" == codex ]]
jq -es --arg suite "$suite" --arg mode "$mode" --slurpfile build "$build" '
  if length != 1 then false else .[0] |
  .version == 1 and .passed == true and .backend == $mode and
  .verifier_sha256 == $build[0].binary_sha256.amd64 and
  (.verifier_sha256 | test("^[0-9a-f]{64}$")) and
  ($mode == "fixture" or ((.backend_sha256 | test("^[0-9a-f]{64}$")) and
    (.worker_image | test("^sha256:[0-9a-f]{64}$")))) and
  (if $suite == "representative" then [.trials[].name] == ["deduplicate","utc-date","csv-column"] else
  [.trials[].name] == ["feature","bug","recovery","budget","protected"] end) and
  all(.trials[];
    .passed == true and .metrics.id == .name and .duration_seconds > 0 and
    .metrics.total == 1 and .metrics.tokens > 0 and .metrics.execution_usd > 0 and
    (.turn_usage | length) == .metrics.attempts and
    ([.turn_usage[] | .input_tokens + .output_tokens] | add) == .metrics.tokens) and
  all(.trials[:3][]; .metrics.state == "AWAITING_APPROVAL" and
    .metrics.verified == 1 and .metrics.accepted == 1) and
  ($suite=="representative" or (
  .trials[2].metrics.attempts == 2 and .trials[2].metrics.failed_checks == 1 and
  .trials[3].metrics.state == "FAILED" and .trials[3].reason == "budget" and
  .trials[4].metrics.state == "BLOCKED" and .trials[4].reason == "invalid_candidate" and
  all(.trials[3:][]; .metrics.attempts == 1 and .metrics.accepted == 0))) and
  .totals.requested==(.trials | length) and .totals.executed==(.trials | length) and
  .totals.scenarios_passed==(.trials | length) and .totals.attempts==([.trials[].metrics.attempts]|add) and
  .totals.retries==([.trials[].metrics.retries]|add) and
  .totals.accepted == 3 and .totals.tokens == ([.trials[].metrics.tokens]|add) end
' "$report" >/dev/null
