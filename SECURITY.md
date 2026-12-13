# Security

**Run this development build only on trusted code or inside a disposable, unprivileged worker isolated by the operator.** Go compilation, vetting, dependencies and tests can run arbitrary code as the invoking user. Even a clean checkout can contain hostile input.

## Operating boundary

- Use a fresh single-purpose identity with no production data, credentials, SSH agent, cloud metadata access, merge token or host control sockets. Restrict network access, writable mounts and resource usage outside the process. Use trusted absolute tool directories and private caches.
- Keep the authority that decides acceptance outside that worker. Give it separately approved policies, tests, tool versions and immutable source snapshots. Treat output from the checkout as untrusted, including diagnostics. Export and store only reviewed evidence.
- The local verifier uses fixed commands, limits time and retained output, and filters inherited variables. These reduce accidental exposure. Same-user processes may still read files, inspect other processes, alter the checkout or caches, or escape a process group. A worktree, another chat, a JSON digest and a passing run confer no authority.
- No release has been established as a trust root. Candidate CI, repository configuration and tests remain editable. Do not grant automatic merge or production access based on these results. Independently authorize changes to any enforcement mechanism. See the [threat model](docs/threat-model.md).

## Workflow boundary

A workflow may transmit the task, source and agent observations to a model service and incur charges. Authorize these inputs and costs first. Use a dedicated, low-privilege Codex home with reviewed configuration, tools and service access. Only the Codex subprocess receives an explicitly set `CODEX_HOME`. A fresh environment cannot prevent a process under the same account from reading files or process state. Keep real secrets away from this worker. If credential isolation is required, use external controls or leave live dispatch disabled.

Keep the state directory private and outside the project. It holds full source snapshots and generated code. Excluding tests from the candidate and checking digests prevent some mistakes. External isolation is required to protect tests, the journal, other workflows and toolchains. Use worker-level resource limits, kill any surviving descendants after abrupt termination and retire sensitive data under a retention policy.

## Independent checks and signers

The [independent harness](docs/independent-verification.md) runs compiled Go WASI guests in wazero without preopened directories, sockets or ambient environment. This limit applies only to those guests. Native compilation, Git, ordinary Go tests and agent execution require separate worker isolation. Use a reviewed Go toolchain, read-only dependencies, private caches and external resource limits. Patch the runtime when security fixes are published.

Keep the [governance policy and signing keys](docs/governance.md) outside the implementation worker. Provision one independently held key per authority. The CI signer must only confirm observed successful checks on the exact candidate revision. Never pass CI signing keys or read tokens to a fork, candidate workflow or test worker. Authorize the trusted coordinator separately and protect its policy digest, external API connectivity, clock, bare repository and deployment identity. A locally selected policy can confer no rights on a protected branch by itself. Monitor and revoke compromised authorities by rotating the protected policy.

## Production workers and hosted changes

The optional [offline worker](docs/phase-7.md#native-verification-worker) separates native checks from the coordinator. Trust only a reviewed, pinned local image and daemon. Use a dedicated disposable machine and restrict host access to the Docker socket. The helper accepts bounded regular files and runs with a read-only root and private temporary storage. Untrusted code still shares the kernel. A compromised worker could fabricate its own results. Keep the independent WASI checks, CI issuer and reviewers separate.

For live synthetic trials, a Bubblewrap launcher restricts filesystem and process visibility. It inherits the external network policy, which must restrict egress to approved destinations. The model client can access its dedicated low-privilege login. Never reuse a personal home or credentials. Unavailable isolation must stop the run.

Hosted GitHub actions require an independently approved policy with a pinned source branch, protected destination and dedicated token. Publication exposes the exact commit and metadata. Merge requires a signed decision and GitHub-enforced strict base freshness. Prohibit administrative bypass, protect workflow changes and reconcile any interrupted request before retry. See the [hosted protocol](docs/phase-7.md#github-pull-requests).

## Reporting a vulnerability

Use the repository's **Security → Report a vulnerability** option if enabled. Otherwise contact the maintainer privately through a verified channel on their GitHub profile. If no private route is available, open a public issue asking for a private contact without disclosing the defect. Include affected version, platform, trust boundary, a minimal harmless reproducer and expected versus observed behavior. Redact secrets and sensitive output. There is no supported stable release yet.
