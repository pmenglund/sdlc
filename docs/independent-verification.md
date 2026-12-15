# Independent CLI verification

A verifier authors a private [specification](../schemas/spec-v1.json) from the task before examining the proposed solution. `generate` works entirely from that file. It turns each input and expected pair of observations into a deterministic test with explicit requirement and case IDs and SHA-256 expectations. It does not infer an oracle from the program. A verifier must supply the expected behavior.

## Reproduce the pricing example

Use a disposable directory outside the repository for protected files. Assume a pure Go root command that prints `128` on its original defective commit and should print `375` after repair. The [executable example](../e2e/gates_test.go) creates the repository and both commits. Run `go test -count=1 -run '^TestGateCheck$' -v ./e2e` to exercise it, including an incorrect candidate that passes its own tests.

```sh
private=$(mktemp -d)
cat > "$private/spec.json" <<'JSON'
{
  "version": 1,
  "requirements": [{
    "id": "PRICE-1",
    "description": "Print the cost of three items at 125 cents each.",
    "source": "INTENT.md",
    "risk": "R1",
    "cases": [{"id":"total","args":[],"baseline_stdout":"128\n","stdout":"375\n"}]
  }]
}
JSON
sdlc generate --spec "$private/spec.json" --out "$private/suite.json"
```

Review the task, generated suite and digest independently. Store the approved digest in a protected channel. The following commands assume the verifier has set `suite_sha` to that approved digest and `base` to the full original commit ID.

```sh
sdlc plan --id cents --suite "$private/suite.json" --digest "$suite_sha"
sdlc run --id cents --step
```

On an isolated implementation worker these commands check the original before dispatch. A complete native baseline must still pass. When a candidate is ready, review the proposed changes and commit the intended files in a separate checkout. Do not replace the entire source tree with the editable subset. The protected verifier uses its own copy of the suite and revisits both commits.

```sh
revision=$(git rev-parse HEAD)
sdlc check --suite "$private/suite.json" --digest "$suite_sha" \
  --base "$base" --revision "$revision" --format json
```

The base must be an ancestor of the clean, distinct HEAD. `check` builds both Git trees from regular blobs and checks the original first. A wrong output is exit 1. A bad digest, invalid identity, unavailable compiler, runtime failure, timeout or output overflow blocks execution with exit 3. The implementation receives only a failed requirement ID from these independent checks. The [governance path](governance.md) reproduces the observations before acceptance.

## Scope and assurance

- `regression` is the default mode. Each requirement needs at least one case where the original and intended outputs differ. For a behavior-preserving refactor use `"mode":"preserve"` with identical expectations. Every case compares exact stdout bytes including line endings after exit 0. There is no automatic baseline exception. A failed compile or unrelated crash cannot confirm a bug.
- Requirement IDs are unique. Each has a description, specification reference, risk floor and at least one test. Only all matching cases verify a requirement. Missing and duplicate cases fail closed. Keep the approved suite digest outside the candidate. A suite that omits a real requirement can still be inadequate. Review the selected examples and challenge them with known-wrong programs.
- Inputs are bounded to 1 MiB per external artifact, 128 total cases, 64 arguments per case and 16 KiB of output per invocation. Each file must have an absolute path with no symlink components and a user-owned, private parent directory outside the project. New artifacts are published once. Protect them with distinct identities and read-only mounts.
- The observed target is `wasip1/wasm`. The adapter uses `go build -trimpath -mod=readonly` with cgo disabled, offline dependencies and no replacement directives. Git batches contain up to 128 blobs and 4 MiB of output. Source trees are bounded to 64 MiB and the compiled module to 32 MiB. Each case gets fresh guest memory, a 128 MiB linear memory limit and five seconds. The runtime provides no host directories, environment, or sockets. The enclosing command has a five-minute deadline.
- Programs requiring native OS behavior, filesystem access or cgo need a different protected harness. Native `verify` and worker test processes run as the caller. Keep them separate from signing credentials. The guest boundary does not isolate the compiler, cache, operating system or verifier from toolchain flaws.
- Records contain source, executable, suite, specification and verifier digests plus observed per-case output hashes. The authoritative subject is the approved **committed** tree. Comparing outcomes on the same toolchain is distinct from establishing equivalence across platforms.
