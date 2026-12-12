# Architecture

A project owns `intent.md` (behavior), `AGENTS.md` (guidance), and `.sdlc/` (local configuration and requirement records). The installed Go binary owns its minimum check set. An independent authority must eventually own the acceptance suite, policy floor, approvals and published evidence.

## One invocation today

```text
cmd/sdlc  -- signals, exit
    internal/cli  -- parse, dispatch and render
        internal/config        -- initialize and validate local inputs
        internal/verification  -- ordered checks, per-check timeouts and verdicts
            internal/runner    -- argv, environment, bounded pipes and process groups
```

The CLI validates inputs before executing tools. Check implementations receive a context, workspace and command execution dependency. Only the verifier interprets observed command results. Reporting cannot change a failing result into a passing one. JSON and human renderings describe the same run. No service, persistent workflow, external module or model call is required.

Use a separate checkout per invocation. The working tree is live, and tests can change it. The process runner controls normal children on Linux. An external worker must control identity, network, filesystem, quotas and writable output. [Security assumptions](threat-model.md) determine where results are useful.

## Later boundaries

The workflow owns persisted state and guarded transitions. Its execution dependency will accept a context plus task/workflow IDs, role instructions, approved artifacts, workspace, source revision, model, effort, grants and budgets. It will return execution and exit status, typed output, artifact and event references, duration, classified errors and optional measured usage and cost. A backend adapter translates these types to the pinned Codex interface. No workflow state depends on terminal text. A reported success remains a proposal.

A separate verifier will bind the original and candidate revisions, acceptance suite, approved policy, executor identity and tools to observed evidence. A policy evaluator will take the maximum of trusted risk floors and project additions. External approval and repository protections retain the final decision.

## Dependency policy design for Phase 4

Use direct imports from `go list -deps -json ./...` for a declared build context. Resolve module-relative patterns against the selected module path. A literal matches exactly. A terminal `/...` matches the package itself and slash-delimited descendants. Thus `internal/domain/...` includes `internal/domain/order` and excludes `internal/domainx`. Reject absolute filesystem paths, traversal, empty segments and other wildcards. Denials take precedence over allowances. Missing package data must block evaluation.

Test the above boundary cases, forbidden domain-to-infrastructure and application-to-CLI imports, importer allowlists and new modules requiring approval. Specify test imports, transitive rules, platform tags and API compatibility separately before enabling enforcement. Package edges cannot assess cohesion, resource ownership or unnecessary abstractions. Request architectural review for those issues.
