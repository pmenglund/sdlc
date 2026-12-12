# Research and interface notes

## Survey on 2026-12-12

Observed with `codex-cli 0.172.0-alpha.2` using `codex --help`, `codex exec --help`, `codex features list` and `codex app-server --help`. The CLI advertised noninteractive execution, fresh or resumed threads, fork, ephemeral sessions, sandbox settings, model selection, JSONL events, output schemas and final-message files. It warned that PATH aliases could not be created on a read-only filesystem. The survey did not authenticate an SDK or execute a live backend task.

Cross-checked against OpenAI's published repository at revision `d2843febf99d23ee3974a2bad7e995a72ba6c4cb`. The upstream revision and installed alpha may differ. Revalidate before selecting a supported backend version.

- The [CLI option definitions](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/exec/src/cli.rs) and [event types](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/exec/src/exec_events.rs) distinguish events from schema-constrained final output. Completion may include input, cached input, output and reasoning token counts. Do not infer billing or correctness from them.
- The [TypeScript SDK](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/sdk/typescript/README.md) wraps the CLI with streamed JSONL, thread and schema support. The [Python SDK](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/sdk/python/README.md) exposes thread, turn and usage APIs. The [app server](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/app-server/README.md) has a richer lifecycle. Local help marks it experimental.
- The [subagent handler](https://github.com/openai/codex/blob/d2843febf99d23ee3974a2bad7e995a72ba6c4cb/codex-rs/core/src/tools/handlers/multi_agents.rs) describes inherited runtime settings, including sandbox, approval policy and working directory. Feature availability varies. This argues for controlling inputs independently and separately testing permission boundaries.
- Local Go 1.27.5 references included `gofmt -h`, `go help build`, `go help test`, `go help environment`, `go doc encoding/json/v2` and `go doc os/exec.Cmd`. They document list-only formatting, single-main build outputs, uncached test invocation, default build flags, JSON decoding behavior and bounded waiting. Validate against each pinned toolchain update.

## Recommendation backlog

User observations about instruction compliance, correlated agent errors, costly retries, model effort and architectural drift are hypotheses. The survey establishes interface availability only. No vendor benchmark or single trial establishes improved quality or cost.

| Decision | Basis and applicability | Proposed test and rollback criterion |
| --- | --- | --- |
| Adopt · independent black-box checks | Local paired pricing fixtures show a specific wrong behavior survives build and vet. | Require the pricing rejection and passing control in CI. Block promotion if either stops distinguishing the two. |
| Experiment · structured Codex execution | Official interfaces above, no runtime reliability data yet. | Pin a CLI and run the [adapter trials](adr/0003-codex.md). Disable live dispatch on lost events, leaked context or unclassified exits. |
| Experiment · adaptive effort | Cost hypothesis from project motivation. | Compare fixed effort against escalation after ordinary failed verification on matched Go tasks. Revert if defects rise, denials trigger retries or total cost fails to improve. |
| Experiment · roles, model routing and instructions | Context overlap may correlate implementation and verification errors. | Vary one factor at a time across identical tasks. Measure surviving mutants and audited defects. Reject savings below the quality floor. |
| Watch · app server and SDKs | Published support exists, operational burden uncertain. | Reconsider if the subprocess API misses required events. Retain the simpler adapter if a trial adds failure modes without measurable gain. |
| Rejected · acceptance by agent declaration or coverage alone | Neither supplies a protected behavioral observation. | Keep control cases where plausible-looking output accompanies a wrong answer. Any replacement must reject them. |

Mark entries **Superseded** with a link to the replacement decision when evidence changes. Retain negative results and the original comparison criteria.
