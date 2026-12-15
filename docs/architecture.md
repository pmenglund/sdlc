# Architecture

A project owns `INTENT.md` (behavior), `AGENTS.md` (guidance), and `.sdlc/` (local configuration and requirement records). The installed Go binary owns its minimum check set. An independent authority must own the acceptance suite, policy floor, approvals and published evidence.

## Execution paths

```text
cmd/sdlc  -- signals, exit
    internal/cli  -- parse, dispatch and render
        internal/workflow      -- plan, lock, journal, dispatch, verify and stop
            internal/workspace -- Git snapshots, digest and check assembly
            internal/agent     -- execution interface, implemented by agent/codex
        internal/proof         -- generated examples, WASI guests and observations
        internal/governance    -- risk, import rules, signatures, CI and ref update
        internal/measurement   -- matched trials, audits and OTLP traces
        internal/artifact      -- external JSON inputs and exclusive publication
        internal/config        -- initialize and validate local inputs
        internal/skills        -- install bundled authoring files and preserve local edits
        internal/verification  -- ordered checks, per-check timeouts and verdicts
            internal/runner    -- argv, environment, bounded pipes and process groups
```

The CLI validates inputs before executing tools. Check implementations receive a context, workspace and command execution dependency. Only the verifier interprets observed command results. Reporting cannot change a failing result into a passing one. JSON and human renderings describe the same run. Standalone verification needs no model, service or persistent workflow. The compiled tool includes wazero for independent checks.

Use a separate checkout per invocation. The working tree is live, and tests can change it. The process runner controls normal children on Linux and macOS. An external worker must control identity, network, filesystem, quotas and writable output. [Security assumptions](threat-model.md) determine where results are useful.

The macOS CLI exposes module validation and repository skill installation. It rejects worker, workflow and governance commands before dispatch. Linux workflows and independent evidence use `/proc/self/exe` to identify the running verifier. Candidate export also requires an exclusive Linux rename.

The [skill installer](../internal/skills/) checks fixed paths relative to pinned directories, rejects links and publishes complete files one at a time. A project directory lock coordinates installers. Avoid concurrent edits while updating. To ship a changed file, append its SHA-256 digest to the matching path in [stock.go](../internal/skills/stock.go), retaining earlier digests. The binary uses this history to recognize unedited files. A repository cannot nominate other paths or checksums for replacement.

## Workflow boundary

The workflow owns persisted state and guarded transitions. Its execution dependency accepts a context plus task/workflow IDs, role instructions, approved artifacts, workspace, source revision, model, effort, grants and budgets. It returns execution and exit status, typed output, normalized event kinds, duration, classified errors and optional usage. The engine identifies the candidate by its path and digest and estimates cost from an operator price. A backend adapter translates these types to the pinned Codex interface. No workflow state depends on terminal text. A reported success remains a proposal.

The local engine uses a single bounded JSON history per workflow. A lock, atomic replacement and replay avoid a database dependency while keeping completed steps recoverable. This trades scalable querying and concurrent writers for a small, inspectable record. See [workflow recovery](workflow.md#recovery).

## Trusted coordinator and measurement

`internal/proof` turns a separate specification into test vectors, builds committed Go programs and runs fresh WASI guests. `internal/artifact` bounds reads and publishes new files exclusively. `internal/governance` measures commits under externally pinned rules, verifies Ed25519 role signatures, reproduces the statement and optionally checks live GitHub Actions results. Only an explicitly authorized integration command may change the approved bare ref.

`internal/measurement` projects journal observations, exports traces and compares matched replays. Its outputs never confer approval. [ADR 0004](adr/0004-protected-execution.md) records the isolation and authority decisions.

## Dependency policy

Use direct imports from `go list -deps -json ./...` for a declared build context. Resolve module-relative patterns against the selected module path. A literal matches exactly. A terminal `/...` matches the package itself and slash-delimited descendants. Thus `internal/domain/...` includes `internal/domain/order` and excludes `internal/domainx`. Reject absolute filesystem paths, traversal, empty segments and other wildcards. Denials take precedence over allowances. Missing package data must block evaluation.

Test the above boundary cases, forbidden domain-to-infrastructure and application-to-CLI imports, importer allowlists and new modules requiring approval. Internal and external test imports are included. Other build contexts, transitive rules and API compatibility require separate checks. Package edges cannot assess cohesion, resource ownership or unnecessary abstractions. Request architectural review for those issues.

## Production boundaries

The [isolation and publication decision](adr/0006-production.md) covers the offline native worker, staged model client and GitHub coordinator. `cmd/sdlc-worker` is an internal container entry point. The coordinator calls `internal/worker` with a private copy of the source, validates the receipt and retains the existing mandatory check order. Hosted writes stay inside the explicitly invoked governance and publication paths. See the [operator guide](phase-7.md) for deployment assumptions.
