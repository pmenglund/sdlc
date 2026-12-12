# 0001 · Build the verifier first

Accepted for Phase 1 on 2026-12-12.

Agent compliance, reasoning cost and test quality vary. A prompt-only pipeline gives the producer control of the verdict. A general workflow platform adds persistence, retries and permission surfaces before the team can measure whether it detects a bug.

Start with a Linux Go 1.27 binary, four commands, independent black-box tests and a fixed sequential verification plan. Use internal packages and the standard library. Go 1.27 is the requested toolchain. Linux provides process groups and descriptor-relative, no-follow file operations. This limits portability. Require cancellation and file safety tests on each new target before claiming support.

Use versioned JSON instead of illustrative YAML. Go's encoding/json/v2 rejects duplicated names, matches exact case and can reject unknown members. Fixed names and ordering keep arbitrary command strings out of policy. The trade-off is a schema change for new behavior. Revisit when project variation is measured. Do not equate a configurable local requirement with a trusted central floor.
