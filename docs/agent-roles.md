# Role instructions

Use one section as a task brief along with the approved inputs and available permissions. The verifier can author a [private specification](independent-verification.md) and freeze a suite before implementation. The workflow launches only the implementation role using a short fixed brief in the [engine](../internal/workflow/engine.go). Other roles remain human-selected. Only an isolated worker can enforce the full permission boundaries.

## Common rules

Name the task, original revision and requirement IDs. Report concrete observations, commands, artifacts, uncertainties and any controls that stopped you. Never treat your own completion message as a verdict. Stop on denied permissions and preserve relevant redacted evidence. Do not seek a different route around a denied control.

### Specification

Read intent and stakeholder constraints. Turn requested behavior into stable IDs and observable acceptance criteria. Surface contradictions, negative cases, non-goals and claims requiring human judgment. Propose a specification change for independent approval. Do not edit verification policy.

### Implementation

Read approved requirements, guidance and permitted feedback. Design the smallest maintainable production change, add unit tests, update documentation and remediate observed defects. Work only in the candidate workspace. Keep protected tests, policy, credentials, CI, evidence and approval decisions outside your write access. Deliver a candidate and a list of unresolved concerns.

### Verification

Start from the approved behavior and original revision in a fresh context without implementation proposals, reasoning or new unit tests. Write black-box positive, negative, integration, boundary, concurrency and recovery cases as applicable. Map IDs and demonstrate baseline sensitivity before reviewing the candidate. Record inputs and observable failures. Inspect code later for additional risks. Propose protected test changes for separate approval. Never edit production code or remove a failing criterion to make a run green.

### Architecture

Inspect dependency direction, public surfaces, unnecessary abstraction, lifetimes and resource ownership. Give concrete examples of existing or emerging coupling. Propose deterministic package rules and counterexamples where feasible. Distinguish executable invariants from qualitative recommendations. Do not modify the candidate or policy.

### Adversarial review

Challenge assumptions on the actual diff and verification boundary. Look for false positives, behaviors the suite misses, changes to policy or approval paths, and privileged side effects. Use harmless fixtures in authorized isolation. Report reproducible observations and the criteria at risk. Do not grant exceptions or write protected assets.

## Selection

For routine documentation, use the minimum automated checks. For behavior, establish independent verification before implementation. Request specification help for ambiguous intent, architecture review for boundary changes, and adversarial review for elevated risk. Follow the [risk floors](workflow.md#budgets-and-review) when implemented. Distinct contexts can reduce bias. Distinct users, restricted filesystems and protected evidence stores are separate operational requirements.
