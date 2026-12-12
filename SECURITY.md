# Security

**Run this development build only on trusted code or inside a disposable, unprivileged worker isolated by the operator.** Go compilation, vetting, dependencies and tests can run arbitrary code as the invoking user. Even a clean checkout can contain hostile input.

## Operating boundary

- Use a fresh single-purpose identity with no production data, credentials, SSH agent, cloud metadata access, merge token or host control sockets. Restrict network access, writable mounts and resource usage outside the process. Use trusted absolute tool directories and private caches.
- Keep the authority that decides acceptance outside that worker. Give it separately approved policies, tests, tool versions and immutable source snapshots. Treat output from the checkout as untrusted, including diagnostics. Export and store only reviewed evidence.
- The local verifier uses fixed commands, limits time and retained output, and filters inherited variables. These reduce accidental exposure. Same-user processes may still read files, inspect other processes, alter the checkout or caches, or escape a process group. A worktree, another chat, a JSON digest and a passing run confer no authority.
- No release has been established as a trust root. Candidate CI, repository configuration and tests remain editable. Do not grant automatic merge or production access based on these results. Independently authorize changes to any enforcement mechanism. See the [threat model](docs/threat-model.md).

## Reporting a vulnerability

Use the repository's **Security → Report a vulnerability** option if enabled. Otherwise contact the maintainer privately through a verified channel on their GitHub profile. If no private route is available, open a public issue asking for a private contact without disclosing the defect. Include affected version, platform, trust boundary, a minimal harmless reproducer and expected versus observed behavior. Redact secrets and sensitive output. There is no supported stable release yet.
