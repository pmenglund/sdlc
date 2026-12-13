# 0003 · Codex execution through a subprocess

Proposed 2026-12-12. Implemented for local evaluation 2026-12-13. Live operation remains unverified.

Run a fresh `codex exec --json --ephemeral` per implementation attempt, with a schema-constrained status, workspace-write sandbox, excluded temporary write roots and approval requests disabled. Use the candidate copy as the working directory and `--skip-git-repo-check` because the copy contains no Git metadata. Send the task as literal stdin. Match `codex --version` to the recorded version before dispatch. The default matches the installed `0.172.0-alpha.2` alpha. Changing that string alone gives no compatibility assurance.

Parse a single ordered thread and turn. Require a completed agent message containing the expected status object and a successful turn and process exit. Keep event kinds, status, timing, usage and classified errors. Discard model text, raw tool output and arbitrary error bodies. Unknown usage stays unknown. A successful turn permits verification. It grants no acceptance authority.

The [interface survey](../research.md) identified TypeScript and Python SDKs and an experimental app server. A CLI subprocess fits Go's cancellation model and avoids an additional language runtime. SDK wrappers may simplify protocol changes. A server may support richer interaction at higher lifecycle complexity. Terminal scraping and an agent supervising its own acceptance were rejected. Separate sessions can still share user settings, files and credentials. Use a dedicated worker and reviewed Codex home.

The [local trial](../development-log/2026-12-13-phase-2.md) covered protocol fixtures, missing usage, partial output, cancellation and denial. An authorized live smoke test, credential isolation and a supported version remain prerequisites for release. Disable live dispatch if the adapter loses required events, leaks context or cannot classify a failed turn. Revisit the SDK or server only if a controlled trial improves those outcomes.
