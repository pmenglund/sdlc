# Developing sdlc

Read [intent](INTENT.md), the [registry](.sdlc/requirements.json), [security model](SECURITY.md) and the latest [development log](docs/development-log/) first. Work at the active [roadmap](ROADMAP.md) gate. Leave unrelated changes intact.

## Guidance

Prefer small internal packages, Go's standard library and direct composition. Explain the need for a dependency, exported API or new role. Keep the entry point thin. Pass contexts across execution boundaries, bound output and concurrency, and return errors with actionable context. Use argument vectors and explicit resource ownership. Preserve meaningful failures.

## Invariants

- Mandatory checks must pass. A missing or skipped result blocks success. Never weaken policy, tests or approved criteria to fit a candidate.
- Keep verification independent of agent claims. Treat build scripts, test code, dependencies, tool output and agent artifacts as untrusted. Never provide privileged credentials or shared sensitive mounts. Use an isolated disposable worker for unfamiliar code.
- Stop at denied permissions, report the blocker and preserve safe diagnostics. Do not route around restrictions. Changes to CI, trusted binaries, approvals, policy or verification rules require independent authorization before adoption.

## Required process

1. Identify requirement IDs and measurable criteria. For behavioral work, have a separate session derive black-box tests from the specification first. Record any shared context or missing independence. Keep verification and implementation ownership separate.
2. Establish the original baseline. For a bug, demonstrate the expected behavioral failure. Compilation or infrastructure errors cannot substitute. Record any exception and its authority.
3. Implement the smallest useful increment. Add unit tests for negative paths, cancellation, resource cleanup, concurrency and malformed input where applicable. Format changes with gofmt.
4. On a trusted or isolated Linux checkout run the [verification commands](README.md#development). Explain unavailable checks. Root `./...` excludes nested fixture modules. Acceptance tests exercise them explicitly.
5. Record results, remaining gaps, decisions and meaningful measurements in the development log. Update the registry, docs and changelog with changes to the contract. Report any unresolved risk for review.

For changes to independent or approval checks, run `go test -count=1 -run '^Test(Gate|TrustedDecision|Experiment)' ./e2e` with synthetic keys and a disposable Git repository. Keep production keys and integration refs outside the development worker. The [governance guide](docs/governance.md) defines the external responsibilities.

The runner enforces a subset of these invariants. Process ordering, authorship, review and authorization are currently human responsibilities. Candidate self-checks are supplementary. Never report independent acceptance based solely on them.
