# Trusted verification and integration

The trusted coordinator supplies a separately reviewed binary, external [policy](../schemas/policy-v1.json), approved SHA-256 pin, suite and exact commit IDs. Grant the coordinator exclusive control of the target ref. A candidate can choose a permissive policy on its own machine. Such a decision must have no authority over the protected repository.

## Trust configuration

Use operator-owned private directories outside the checkout. Keep the seed in a regular file owned by the signer with mode 0400 or 0600 and only one hard link. The open file descriptor is checked before reading. Never commit private seeds, store them under the workflow root or expose them to build and test processes. Issue one Ed25519 keypair per role with an approved key management tool. Provision each signer separately with a file containing its 32-byte seed in hex. Provision the coordinator with the matching **public** keys only. The CLI accepts lowercase hex public keys. Rotate a key by independently approving a new policy and invalidating old signatures.

The example below shows the shape. Replace all placeholders with approved values. Do not derive trust pins from the candidate during a job.

```json
{
  "version": 1,
  "project": "example/checkout",
  "verifier_digest": "<sha256 of approved sdlc binary>",
  "config_digest": "<sha256 of approved .sdlc/config.json>",
  "suite_digest": "<sha256 of approved suite file>",
  "ci": {
    "enabled": true,
    "workflow": ".github/workflows/verify.yml",
    "digest": "<sha256 of approved workflow>",
    "github": {
      "repository": "example/checkout",
      "branch": "main",
      "job": "go",
      "steps": ["Run Go gates independently of the candidate verifier"]
    }
  },
  "public_keys": {
    "ci": "<CI public key>",
    "human": "<human public key>",
    "reviewer": "<independent reviewer public key>",
    "adversarial": "<adversarial reviewer public key>"
  },
  "architecture": {
    "version": 1,
    "rules": [
      {"package":"internal/domain/...","forbid_imports":["internal/transport/..."]},
      {"package":"internal/storage/...","allow_importers":["internal/application/..."]}
    ]
  },
  "floors": [{"prefix":"internal/payments","risk":"R3"}],
  "isolated_root_tests": true,
  "auto_accept": false,
  "merge": {"enabled":false}
}
```

`isolated_root_tests` adds the root Go test binary under WASI. At least one test must pass and skips block this check. Tests must fit the guest limits. These untrusted tests are supplemental. The independently generated suite and external CI decision are still required. Native verification belongs in a separate disposable worker with no credentials. Do not enable trust in this project's candidate CI by copying this example.

## Architecture and risk

`sdlc architecture --rules /private/rules.json` takes the `architecture` object as a standalone file. It uses the host Go build context and `go list -deps` with selected JSON fields. It checks direct module-local imports including test imports. External dependencies and transitive import reachability are outside these rules. An incomplete or truncated graph blocks. A literal is exact, `.` is the root, `...` matches all local packages and `pkg/...` includes `pkg` and its slash-delimited descendants. An importer must satisfy every applicable allowlist and no denial. A prefix sibling such as `pkgx` is separate.

`sdlc risk --base "$base" --revision "$revision"` inspects both sides of the Git diff, including deletions and renames. The standalone command reports built-in risk. Governance takes the maximum of that risk, matching project floors and all approved requirement risks. Examples of conservative floors follow.

| Tier | Signals | Required signatures |
| --- | --- | --- |
| R0 | Non-executable Markdown | CI and human unless explicit low-risk automatic acceptance is enabled |
| R1 | Local Go implementation | Same as R0 |
| R2 | Exported declarations, concurrency, database access or module changes | CI, reviewer, adversarial and human |
| R3 | Security-sensitive names, unsafe execution, destructive calls, executable or unclassified files | CI, reviewer, adversarial and human |

The classifier uses paths and syntax. It cannot determine all semantic effects. Increase scrutiny with external floors. The standard gate rejects any edit to original Go tests, `.github`, `.sdlc`, `.agents`, `.codex`, `AGENTS.md`, `acceptance` or `e2e`. Those changes require a separately authorized control update.

## Decision protocol

The following shell fragments describe distinct roles on separate hosts. Stage the same reviewed artifacts under each role's private paths. The approval subject is the hash of the exact statement file, including its final newline.

1. The verifier checks a clean committed checkout, pins and policy, inspects architecture and risk, and runs the independent baseline and candidate. Save the digest returned by `evidence` through a trusted channel.

```sh
sdlc evidence --base "$base" --revision "$revision" --suite "$suite" \
  --policy "$policy" --pin "$policy_sha" --out "$statement" --format json
```

2. The CI issuer checks its protected controller's verdict for the exact revision. Only after all required jobs pass may it sign. `--passed-checks` is an assertion by this trusted issuer. It must match the pinned project's ordered check names exactly. Use `formatting,build,vet,unit,race` when race is required. Never sign an arbitrary uploaded pass report. A person or review service performs the required independent review and uses its own role and key, omitting `--passed-checks`.

```sh
sdlc endorse --policy "$policy" --pin "$policy_sha" --revision "$revision" \
  --evidence "$statement" --confirm "$statement_sha" --role ci \
  --passed-checks formatting,build,vet,unit --key "$ci_seed" --out "$ci_sig"
```

3. The coordinator checks unique role signatures, project, revision, policy digest, statement digest and a 24-hour validity window. It independently regenerates the statement, including the observed program hashes. Mismatches block. Include one `--signature` per required role. The example is a manually reviewed R1 decision.

```sh
sdlc accept --base "$base" --revision "$revision" --suite "$suite" \
  --policy "$policy" --pin "$policy_sha" --evidence "$statement" \
  --signature "$ci_sig" --signature "$human_sig" --run-id "$run_id"
```

When `ci.github` is present, the coordinator additionally queries GitHub's Actions API for the named repository, successful push run on the exact SHA and workflow path, active workflow and a single successful latest job with every named step completed successfully. Set `ci.github.branch` to bind the push to both the configured source repository and the exact branch. Omitting it retains the older revision-only behavior. The coordinator rejects partial job listings, redirects and service errors. Provide a read-only `SDLC_GITHUB_TOKEN` on the trusted coordinator for private repositories. Without `ci.github` omit `--run-id`. The signed CI issuer is then the external authority on job execution. Disabling CI in policy always blocks.

4. `accept` does not move a ref. `merge` takes the same inputs, revalidates everything and requires an independently pinned `merge` object containing `enabled: true`, `bare_repository` (an absolute path) and `branch`. The approved **bare** integration repository must already contain the two commits. An atomic `git update-ref` advances the branch from the exact approved base only when it is an ancestor of the target. The directory must be the canonical bare repository root without symlinks. A stale tip or symbolic branch fails. The ref update uses `--no-deref` to avoid redirecting the write. The command performs no fetch, push, remote configuration or hosted pull request merge.

Run `go test -count=1 -run '^TestTrustedDecision$' -v ./e2e` for a completely local exercise with disposable keys and a bare repository. Run `go test -count=1 -run '^TestProtectedActions$' -v ./internal/governance` for simulated API denials, disabled workflows, skipped steps and bad revisions.

## Hosted change management

Use [the GitHub procedure](phase-7.md#github-pull-requests) for `pr-open`, `pr-status` and `pr-merge`. The `pull_requests` policy is separate from the bare repository `merge` object. Existing policies confer no hosted merge permission.
