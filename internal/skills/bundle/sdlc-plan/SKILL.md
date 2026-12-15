---
name: sdlc-plan
description: Create or revise PLAN.md for an SDLC implementation plan, normally from an accepted SPEC.md and its INTENT.md, or from an explicit standalone planning request. Ground ordered work and validation in the selected project.
---

# SDLC Plan

Turn an agreed outcome and design into an implementation plan that another engineer can execute without the conversation. Produce one authoritative `PLAN.md` for the selected initiative.

Adapted from [Claude Academy's planning lesson](https://academy.claude.com/courses/ai-native-sdlc-playbook/plan-mode): inspect the code, make implementation choices reviewable, and iterate with the engineer before implementation.

## Workflow

```text
idea
  ↓
INTENT.md      # WHAT + WHY
  ↓ approved
SPEC.md        # WHAT EXACTLY + DESIGN
  ↓ approved
PLAN.md        # HOW + ORDER
  ↓ approved
code / tests / PR
```

## Establish the input and destination

- Honor an explicit output path. Otherwise use `PLAN.md` in the selected project's root, normally beside `SPEC.md` and `INTENT.md`. In a monorepo, infer the owning project from the selected source documents and requested change; clarify only if multiple locations remain plausible.
- Normally read the accepted `SPEC.md` and its referenced `INTENT.md`. Use the exact filename in links. Check their review status and confirm the selected documents describe the same initiative. Acceptance already given explicitly in this conversation counts for the unchanged reviewed content.
- This skill drafts a document. The Linux CLI command `sdlc plan` snapshots a committed task for execution. It defaults to `INTENT.md` and can select another tracked task with `--intent path`. Do not start a workflow unless requested.
- If required source acceptance is missing, prepare a concise account of the pending decisions and obtain explicit human confirmation of the source before drafting the downstream plan. Do not invent acceptance or quietly promote a draft.
- An explicit request for a standalone implementation plan may proceed without upstream documents. Capture the agreed outcome and constraints in the plan; do not manufacture `INTENT.md` or `SPEC.md` or force the full chain onto a small change.
- Read an existing `PLAN.md` before revising it. Preserve manual edits and established decisions. If it describes another initiative, surface the conflict and resolve the destination before writing.

## Ground the plan

- Read applicable project instructions and inspect the relevant implementation, interfaces, tests, configuration, and dependency definitions. Use the actual checkout and current source documents as evidence.
- Identify the smallest coherent change that satisfies the requirements. Resolve implementation questions through targeted inspection before asking the user to supply discoverable facts.
- Ask focused questions only for decisions that materially change behavior, scope, risk, or acceptance. Record consequential tradeoffs and why the chosen approach fits the requirements.
- Trace each meaningful requirement or success criterion to an implementation step and a verification method. Reuse source identifiers if present; concise links or descriptions are sufficient otherwise.
- If the design conflicts with the code or requires an upstream scope change, explain the conflict and obtain the user's decision. Do not silently rewrite upstream documents or reinterpret their requirements.
- Safe read-only checks may establish feasibility. Report whether a check ran and what it proved. Keep planned commands and expected outcomes distinct from observed results; never invent test targets or passing evidence.

## Draft PLAN.md

Use [assets/PLAN.md](assets/PLAN.md) as a flexible outline. For small changes, combine related sections and omit inapplicable boilerplate instead of filling every heading. Reference upstream documents and restate only the context needed to execute the plan without the conversation. Preserve actionable steps, validation, material risks or open decisions, and review state. Include detail only when it resolves a decision or helps implementation or verification; honor the user's requested structure. Replace placeholders and cover the applicable items below:

- The outcome, boundaries, source documents, and enough context to act without the conversation. Use relative source links where possible and identify source revisions or dates when available.
- The chosen approach and concrete affected files or components, distinguishing new files from existing ones. Explain interface and data-flow changes when they matter to implementation.
- Dependency-ordered steps with a specific change, affected paths, and a completion check for each step. Keep steps independently understandable; group trivial edits instead of creating a task per line of code.
- Exact validation commands grounded in the repository, their working directory, important prerequisites, the cases they cover, and expected observable outcomes. Include relevant integration or visual checks when they are needed to demonstrate the intended behavior.
- The highest-impact risks, alternatives considered where meaningful, and applicable migration, rollout, monitoring, and rollback steps. State execution prerequisites and stop conditions for operational work without performing it.
- Explicit unresolved decisions or unavailable evidence. An incomplete plan remains a draft; do not label it ready for implementation while consequential decisions are unresolved.

## Review and revision

- Re-read the destination immediately before writing; accommodate changes since the earlier read. Preserve creation metadata, update the revision date, and set new plans to `Status: draft`.
- Present the written draft, the key choices, and any decisions that need review. Invite corrections against the concrete artifact. Ask whether it covers what could break, the riskiest step, and the evidence that will prove completion only when those remain substantive review questions.
- Record `Status: accepted`, the actual acceptor, and acceptance date only after explicit human acceptance of that content. Reuse acceptance already given for the unchanged version. Do not infer an identity or date that is unknown.
- Substantive revisions reset status to `draft` and acceptance fields to `Not yet` until reviewed again. Preserve accepted status for purely editorial changes that do not alter meaning.
- If an upstream document changes, assess its effect on the plan before reusing prior acceptance; affected implementation decisions require review again.
- Creating or accepting this artifact does not itself authorize implementation, commits, publication, or infrastructure changes. Complete document work and stop at the planning boundary unless a separate explicit request authorizes subsequent work.
- In native Plan mode, perform permitted inspection and present the draft in conversation. Defer all file writes and acceptance-metadata updates until the mode permits them.

## Completion

Check that the plan names the work, its order, and the evidence of success; matches its sources; contains no unexplained placeholders; and honestly records unresolved items and review status. Link the resulting artifact and summarize the remaining review decisions. Do not describe an accepted plan as implemented or validated behavior.
