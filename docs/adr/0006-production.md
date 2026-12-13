# 0006 · Isolation, publication and release identity

Proposed on 2026-12-13. Operator approval is required before deployment.

## Native checks

Use a small separate Go entry point inside a network-disabled Docker image. The existing CLI stays the single user-facing executable. Packaging the helper separately keeps archive ingestion and arbitrary native test execution out of the host command surface. The image uses the operator's pinned SDK, with no base image download. Selecting the worker by its local content ID avoids resolving tags during a job. Bounded archive input removes the need for a writable project mount. Containers cost startup and compilation time. An untrusted guest can still influence its own observations. Retain independently controlled verification and use an expendable daemon host.

A model client needs different capabilities. The live trials use a separate, digest-checked client with a staged workspace and Bubblewrap mount and process isolation. Operator-controlled network rules and dedicated low-privilege login credentials remain essential. Neither sandbox needs the other sandbox's credentials.

## Hosted coordination

Keep the designated base branch, permitted task branch and CI checks in the signed policy's scope. Use a fresh bare repository for any optional object upload. Never pass the publication token to a checkout's Git hooks. Check exact head and base identities before making changes. GitHub performs the final head comparison and enforces branch protection. Only an explicit allow flag in the externally pinned policy can enable hosted merge.

## Release identity

Run negative controls separately from representative tasks so that a correctly stopped candidate cannot inflate implementation success. Reproduce a decision for each accepted task. Retain raw timings and borrowed fixture prices as distinct observations. Require a reviewer to pin both live reports and both executable identities before issuing hosted provenance. Reports alone cannot establish that a particular service or identity generated them.
