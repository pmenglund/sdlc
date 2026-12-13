# Research and interface notes

## Survey on 2026-12-12

Observed with `codex-cli 0.172.0-alpha.2` using `codex --help`, `codex exec --help`, `codex features list` and `codex app-server --help`. The CLI advertised noninteractive execution, fresh or resumed threads, fork, ephemeral sessions, sandbox settings, model selection, JSONL events, output schemas and final-message files. It warned that PATH aliases could not be created on a read-only filesystem. The survey did not authenticate an SDK or execute a live backend task.

Cross-checked against OpenAI's published repository at revision `d2843febf99d23ee3974a2bad7e995a72ba6c4cb`. The upstream revision and installed alpha may differ. Revalidate before selecting a supported backend version.

- The [CLI option definitions](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/exec/src/cli.rs) and [event types](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/exec/src/exec_events.rs) distinguish events from schema-constrained final output. Completion may include input, cached input, output and reasoning token counts. Do not infer billing or correctness from them.
- The [TypeScript SDK](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/sdk/typescript/README.md) wraps the CLI with streamed JSONL, thread and schema support. The [Python SDK](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/sdk/python/README.md) exposes thread, turn and usage APIs. The [app server](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/app-server/README.md) has a richer lifecycle. Local help marks it experimental.
- The [subagent handler](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/core/src/tools/handlers/multi_agents.rs) describes inherited runtime settings, including sandbox, approval policy and working directory. Feature availability varies. This argues for controlling inputs independently and separately testing permission boundaries.
- Local Go 1.27.5 references included `gofmt -h`, `go help build`, `go help test`, `go help environment`, `go doc encoding/json/v2` and `go doc os/exec.Cmd`. They document list-only formatting, single-main build outputs, uncached test invocation, default build flags, JSON decoding behavior and bounded waiting. Validate against each pinned toolchain update.

## Phase 2 adapter trial · 2026-12-13

The installed CLI's `exec --help` and the event definitions above informed the version check, ephemeral turn, output schema and JSONL parser. The installed CLI reported the expected version. The local adapter reached a stopped workflow on a live attempt. A separate read-only readiness check observed thread start, turn start and service errors including HTTP 403. No successful live response or usage was measured. See [the trial record](development-log/2026-12-13-phase-2.md). The successful protocol tests use a local executable double. They exercise cancellation and failure semantics independently of service availability.

## Execution, authority and telemetry · 2026-12-13

The downloaded `github.com/tetratelabs/wazero@v1.12.0` source in the verified Go module cache documents memory limits, cancellation, argument handling and the default empty filesystem and environment in `config.go`. The [dependency lock](../go.sum) pins its content. A Landlock ABI probe on this worker returned ENOSYS. The selected guest boundary was tested on both an application and a compiled test executable. It supports a subset of Go projects.

The [OpenTelemetry trace types](https://github.com/open-telemetry/opentelemetry-proto/blob/main/opentelemetry/proto/trace/v1/trace.proto) and [collector request](https://github.com/open-telemetry/opentelemetry-proto/blob/main/opentelemetry/proto/collector/trace/v1/trace_service.proto) were inspected at file hashes `783d04672fc7eeb66092604aa7494e0c1709144f` and `efbbedbe4545a6f809e8cdbd699379cbc16e1a1f`. The offline exporter uses a single resource and instrumentation scope. The local test checks the envelope, span count and absence of the private state path. Delivery to an external collector was outside the trial.

The GitHub connector confirmed the previous Verify push run and its successful `go` job, including the independent Go gates and candidate CLI steps. The new protected Actions adapter was tested with controlled API responses. It was not used to make a hosted authorization decision.

## Recommendation backlog

User observations about instruction compliance, correlated agent errors, costly retries, model effort and architectural drift are hypotheses. The survey establishes interface availability only. No vendor benchmark or single trial establishes improved quality or cost.

| Decision | Basis and applicability | Proposed test and rollback criterion |
| --- | --- | --- |
| Adopt · scoped WASI observations | Local guest probes denied actual host reads and writes and a loop respected cancellation. | Limit use to compatible commands. Stop on a failed isolation probe or a mandatory platform mismatch. |
| Experiment · matched routing and review | Synthetic paired runs demonstrate accounting and control flow only. | Require independent review and a prespecified quality floor before adopting any model or cost change. Reject unmatched runs or missing costs. |
| Watch · offline telemetry | Official wire schema and local envelope checks. | Validate against a real collector before enabling transport. Stop on dropped spans or sensitive attributes. |
| Adopt · independent black-box checks | Local paired pricing fixtures show a specific wrong behavior survives build and vet. | Require the pricing rejection and passing control in CI. Block promotion if either stops distinguishing the two. |
| Experiment · structured Codex execution | Official interfaces above, no runtime reliability data yet. | Repeat the [adapter trials](adr/0003-codex.md) with a supported version and authorized worker. Disable live dispatch on lost events, leaked context or unclassified exits. |
| Experiment · adaptive effort | Cost hypothesis from project motivation. | Compare fixed effort against escalation after ordinary failed verification on matched Go tasks. Revert if defects rise, denials trigger retries or total cost fails to improve. |
| Experiment · roles, model routing and instructions | Context overlap may correlate implementation and verification errors. | Vary one factor at a time across identical tasks. Measure surviving mutants and audited defects. Reject savings below the quality floor. |
| Watch · app server and SDKs | Published support exists, operational burden uncertain. | Reconsider if the subprocess API misses required events. Retain the simpler adapter if a trial adds failure modes without measurable gain. |
| Rejected · acceptance by agent declaration or coverage alone | Neither supplies a protected behavioral observation. | Keep control cases where plausible-looking output accompanies a wrong answer. Any replacement must reject them. |

Mark entries **Superseded** with a link to the replacement decision when evidence changes. Retain negative results and the original comparison criteria.
