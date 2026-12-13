# 0004 · Independent observation and authority

Implemented for controlled deployments on 2026-12-13. Deployment approval remains external.

## Context

A native Go test can run arbitrary code. This worker does not expose a usable Landlock ABI. Filtering environment variables and preparing a second directory still leave same-user file access. Independent tests must exercise a real program without exposing the expected result, signing keys or the evidence store.

## Decision

Generate deterministic argument and stdout tests from the externally reviewed task. Use separate committed inputs, compare both programs under WASI and record digests of every observation. A generated program cannot edit its verifier or see the independent expectations through a mounted directory. Use the pinned Go library wazero v1.12.0 to instantiate one guest per case. The runtime avoids dependence on a separately installed WASI executable. The cost is a new runtime dependency, memory overhead and a narrower guest target. Its indirect dependency is `golang.org/x/sys`. Re-evaluate both at upgrades.

An external native worker remains necessary for Linux behavior, the race detector, cgo and ordinary Go checks. A signed assertion from a protected CI issuer binds those checks to the reviewed statement. Optionally require direct GitHub Actions confirmation too. Reproduce the statement on acceptance instead of trusting a saved pass. Separate Ed25519 roles keep a single implementation agent from unilaterally approving a candidate when the operator correctly protects the keys.

Only an explicit merge command with positive external policy can atomically fast-forward a preloaded bare repository. Limiting this first integration to local Git avoids giving an untrusted implementation worker a remote write token. A hosted merge service and secret storage remain deployment decisions.

## Alternatives and residual risk

Model-written test proposals require an approval path before changing acceptance. Compiling operator-supplied examples first makes the expected observation explicit and auditable. A native sandbox or VM would cover more software at a higher provisioning cost. Host compiler, cache, runtime and service vulnerabilities remain possible. A user able to select their own policy or rewrite the protected ref can manufacture a local decision. The deployer must control both. Approval timestamps use the coordinator's clock and expire after 24 hours. Key changes require a new policy pin and reapproval.

OpenTelemetry export uses a bounded offline JSON request. This keeps network destinations and credentials outside the worker. A matched pair and sampled review record support controlled trials. No runtime automatically changes trusted policy or selects a winning model from a single comparison.
