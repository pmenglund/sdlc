# Measurement plan

## Available observations

The CLI reports check names, states, command arguments, observed exit codes, elapsed milliseconds, output truncation, configured timeout and binary/toolchain metadata. Duration includes process startup and normal cleanup. A skipped check has zero recorded execution time and no exit code. A missing exit code means no normal exit was observed. These are local command results. There are no model, billing, review or workflow metrics yet.

## Definitions for experiments

Select a cohort of tasks by start time and report its observation window, unfinished work and risk mix. Keep experimental cohorts separate from production. Freeze the policy and definition of independent acceptance before comparing strategies.

| Measure | Definition |
| --- | --- |
| Total cost per independently accepted task | All development, verification, failed attempts, infrastructure and priced review in the cohort divided by distinct independently accepted tasks. Disclose unit prices and unpriced components. |
| Token efficiency | Sum provider usage across all attempts and verification roles. Divide separately by independent acceptances and distinct verified task/requirement pairs. Report cached inputs as a subset when provider semantics specify that. |
| First-attempt success and acceptance | Tasks accepted on the first implementation attempt, and all accepted tasks, each divided by all started tasks. Report blocked and cancelled counts. |
| Verification and infrastructure | Runs with observed violations and runs with execution errors, each divided by attempted verification runs. Count retries and architectural violations separately. |
| Human effort and latency | Count interventions and review minutes. Measure elapsed time from recorded intent to independent acceptance and report unfinished durations separately. |
| Quality | Track defects discovered after acceptance over a fixed window. Adjudicate sampled rejections and passes against an independent reference to estimate mistaken rejections and missed defects. Report denominators, sampling and uncertainty. |

An unknown price, unobserved count or zero denominator makes the corresponding aggregate unavailable. Never substitute zero. Include failed experiments, retries and verification overhead. Compare source coverage separately from requirement mappings and observed behavioral coverage.

## Replay and retention

Capture immutable starting source, task, approved registry, protected suite, policy and framework versions, environment image, model, effort, role configuration, recorded results and pricing. Pair trials on identical inputs. Randomize order, repeat where variability matters and publish quality, cost and uncertainty together. Do not reward weaker checks.

Later emit structured events and OpenTelemetry spans keyed by workflow, attempt and check. Keep raw prompts and source out of metrics. Use bounded labels, quotas, retention windows and access controls. Redact before collection and delete temporary worker output after export. No long-term evidence store is provided today.
