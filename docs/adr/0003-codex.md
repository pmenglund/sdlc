# 0003 · Codex integration direction

Proposed for Phase 2 on 2026-12-12. No backend has shipped.

Prefer a fresh, noninteractive `codex exec --json` per role with schema-constrained final artifacts and a restricted working directory. Consume typed events with size limits and a version-tested parser. Treat missing usage as unknown. A reported turn completion is an execution event. Only independent checks can satisfy a workflow gate. Require separate execution identities for permission isolation.

The [interface survey](../research.md) identified TypeScript and Python SDKs and an experimental app server. A CLI subprocess fits Go's cancellation model and avoids an additional language runtime. SDK wrappers may simplify protocol changes, while the server may support richer interaction at higher lifecycle complexity. Terminal scraping and an agent supervising its own acceptance were rejected. Subagents may share settings or history, so require explicit inputs instead of assuming isolation.

Before adoption, pin and smoke-test a supported version in a disposable worker. Cover malformed events, missing usage, partial output, cancellation, permission denial and credential separation. Revisit the adapter if the event contract cannot reliably distinguish a failed turn from an interrupted transport. Do not depend on an alpha installation for release policy.
