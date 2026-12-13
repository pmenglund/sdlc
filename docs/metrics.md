# Measurement plan

## Available observations

The CLI reports check names, states, command arguments, observed exit codes, elapsed milliseconds, output truncation, configured timeout and binary/toolchain metadata. Duration includes process startup and normal cleanup. A skipped check has zero recorded execution time and no exit code. A missing exit code means no normal exit was observed. These are local command results. Workflow JSON also reports attempt counts, event times, the configured model and effort when supplied, and per-turn input, cached input and output tokens when available. Total tokens sum input and output once. A configured blended USD price gives a local estimate per million tokens. Missing usage makes cumulative usage and cost unknown. There is no provider billing reconciliation. `report` records a positive acceptance only after reproducing the [signed decision](governance.md) and matching the original source, assembled candidate, program, verifier and suite. Supply the same authority and revision arguments as `accept`. A workflow by itself cannot provide this decision.

## Run a matched experiment

Start from an approved, pinned suite. Set the review rate, quality floor and worker costs on the initial plan. The sample below assumes the same isolated worker setup and exact original checkout for both runs. Values are illustrative.

```sh
sdlc plan --id reference --suite "$suite" --digest "$suite_sha" \
  --sample-percent 100 --quality-floor 100 --environment "$image_id" \
  --usd-per-hour 2 --usd-per-million 5
sdlc run --id reference
sdlc replay --id reference --new-id trial --model "$initial_model" \
  --reasoning low --retry-model "$repair_model" --retry-reasoning high
sdlc run --id trial
sdlc report --id trial --otlp "$private/trial.json" --format json
sdlc compare --id reference --against trial --format json
```

Replay creates a new plan. It refuses a running reference, changed revision or mismatched source, platform or verifier. The operator must pin the actual worker image externally. `--environment` is descriptive. The trial inherits the task, suite, policy, limits, threshold and sampling rate. Initial model and reasoning can be overridden. Supply the desired retry overrides explicitly. Omitted retry overrides keep the trial at its initial settings. Only a failed candidate check enables rerouting. Use `--usd-per-million` on replay for a different blended estimate.

The report includes elapsed time, cumulative operation time, agent and Go check time, attempt counts and verification outcomes. Operation timing includes both failed and successful turns, baseline verification and candidate checks. Idle time is excluded from worker cost. An unresolved operation leaves cumulative usage and price unavailable. Specify `--additional-usd` on an accepted report for all CI, human review and other costs outside the journal. A per-acceptance figure is omitted unless both price inputs, external costs and a matched acceptance are available. These per-run estimates are distinct from the cohort metric below.

A fixed hash of source, task path and suite selects the same tasks for review in matched runs. A reviewer should assess the result independently before recording a verdict. The following example records a passing adjudication on a sampled trial.

```sh
sdlc audit --id trial --verdict pass --minutes 8 --out "$private/review.json"
sdlc compare --id reference --against trial --audit "$private/review.json" --format json
```

Comparison reports both arms, including failures, and deltas where prices or usage are available. The command can succeed with `quality_met=false`. A qualifying trial needs a complete passing candidate, matching nonempty requirement sets, no loss of verified requirements, the prespecified minimum and agreement on any sampled review. A lower threshold never relaxes a mandatory check. The audit is a local experiment record with no signing or merge authority. The CLI never automatically adopts a strategy.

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

`report --otlp` writes a bounded OpenTelemetry JSON trace request with one workflow span and one span per recorded operation. It emits no prompts, raw tool messages, source, model reasoning or filesystem paths. The operator controls collection and transport. Keep raw prompts and source out of metrics. Use bounded labels, quotas, retention windows and access controls. Redact before collection and delete temporary worker output after export. No long-term evidence store is provided today.

## Benchmark a cohort

Specify 1–100 distinct, stopped workflow IDs from a single project and state directory. Include failures, cancellations and authorization stops in the selection. A duplicate, absent or unfinished workflow blocks the report with exit 3. Unselected runs have no effect.

```sh
sdlc benchmark --ids reference,trial --state-dir "$state" --format=json
```

The `benchmark` result counts each workflow once and sums attempts, retries, failed checks, execution errors, elapsed and busy milliseconds. Durations sum the individual observations and may overlap in wall-clock time. Verification rate is the fraction of observed requirement instances that passed, when a baseline supplied a denominator. Completed agent usage survives rejection of a protected input during verification. An unresolved effect leaves its costs unknown.

An acceptance requires the same signed inputs as `accept` and an explicit `--accepted-id` in the cohort. The CLI reproduces the decision against the current clean HEAD and matches the exact source, verifier, program and suite. It can bind one decision in a single invocation. Other verified candidates count as pending. To compare independently accepted revisions, reproduce a report per checkout as the [downstream trials](phase-6.md) do. Keep each acceptance associated with its own input digest.

```sh
sdlc benchmark --ids reference,trial --accepted-id trial --state-dir "$state" \
  --policy "$policy" --pin "$policy_sha" --base "$base" --revision "$revision" \
  --suite "$suite" --evidence "$evidence" --signature "$ci_sig" \
  --additional-usd "$total_review_and_ci_cost" --format=json
```

The example assumes an R1 automatic acceptance policy. Include all other required signatures and the protected run ID when configured. Acceptance rate divides bound acceptances by selected tasks. The cost per acceptance is total model, worker and externally reported spending across all selected workflows divided by bound acceptances. Missing rates, incomplete usage, missing external spending or zero acceptances omit the affected estimate. Supply external spending once per cohort.
