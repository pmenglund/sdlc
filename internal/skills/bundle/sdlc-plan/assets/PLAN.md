<!-- Flexible outline: combine related sections for small changes, omit inapplicable boilerplate, and reference upstream documents instead of repeating them. Retain the context, steps, validation, material risks or open decisions, and review state needed to execute the plan. Remove this authoring note from the generated document. -->

# Plan: {initiative title}

Author: {confirmed author or Unknown}
Created: {YYYY-MM-DD}
Updated: {YYYY-MM-DD}
Status: draft
Accepted by: Not yet
Accepted on: Not yet

## Outcome and sources

{The agreed outcome, scope boundaries, and essential context for an engineer who has not seen the conversation.}

{Link the selected SPEC.md and referenced INTENT.md using relative paths where possible; identify the reviewed source versions or dates when available. For an explicitly standalone plan, summarize the source request instead.}

## Approach

{The chosen implementation approach, material interface or data-flow changes, and consequential tradeoffs. Identify existing components to reuse and genuinely new components.}

## Implementation steps

1. **{Concrete step title}**
   - Change: {specific behavior and affected existing or new paths}
   - Depends on: {prerequisite step or None}
   - Complete when: {observable completion check; connect to a source requirement or success criterion}
2. **{Next concrete step title}**
   - Change: {specific behavior and affected existing or new paths}
   - Depends on: {prerequisite step or None}
   - Complete when: {observable completion check; connect to a source requirement or success criterion}

## Validation

| Requirement or success criterion | Check and working directory | Cases and expected outcome |
| --- | --- | --- |
| {source reference or short description} | {exact grounded command or concrete manual check; working directory} | {cases and observable result} |

{Required tools, credentials, fixtures, or environment prerequisites. Separate any checks actually run while planning and their results from checks proposed for implementation.}

## Risks and operational steps

{Include only when applicable: the main failure risks and mitigations; migration and rollout order; monitoring evidence, stop conditions, and rollback procedure. Omit this section when it adds no useful information.}

## Open decisions and evidence gaps

{Consequential unresolved questions, their effect on the plan, and the evidence or decision needed to resolve each. Write None when resolved.}
