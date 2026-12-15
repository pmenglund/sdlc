#!/usr/bin/env bash
# Create a disposable Git repository. Print only its path for shell callers.
set -euo pipefail
umask 077
unset CDPATH

if (( $# != 0 )); then
  echo "Usage: $0" >&2
  exit 2
fi

checkout=$(cd "$(dirname "$0")/.." && pwd -P)
fixtures="$checkout/testdata"
parent=$(cd -- "${TMPDIR:-/tmp}" && pwd -P)
repo=$(mktemp -d "$parent/sdlc-pricing.XXXXXXXX")
trap 'rm -rf -- "$repo"' EXIT
cd "$repo"

# Ignore inherited repository paths, Git configuration, templates and hooks.
sample_git() {
  env -i PATH="$PATH" HOME="$repo" TMPDIR="$parent" \
    GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null \
    git -c user.name="SDLC Sample" -c user.email=sample@example.invalid "$@"
}

sample_git init -q -b main --template=
cp "$fixtures/pricing/go.mod" "$fixtures/pricing/total_test.go" "$fixtures/wrong-total/total.go" .
for stage in intent spec plan; do
  src="$checkout/internal/skills/bundle/sdlc-$stage"
  dest=".agents/skills/sdlc-$stage"
  mkdir -p "$dest/agents" "$dest/assets"
  cp "$src/SKILL.md" "$dest/"
  cp "$src/agents/openai.yaml" "$dest/agents/"
  cp "$src/assets/$(printf '%s' "$stage" | LC_ALL=C tr '[:lower:]' '[:upper:]').md" "$dest/assets/"
done
mkdir .sdlc
cat > .sdlc/config.json <<'EOF'
{
  "version": 1,
  "required": ["formatting", "build", "vet", "unit"],
  "timeout_seconds": 120
}
EOF
cat > README.md <<'EOF'
# Pricing

Three items at 125 cents each should cost 375 cents. Run `sdlc verify` on
`main` to see the passing checks. Switch to `broken` with `git switch broken`
and run it again. The unit test reports 128 cents and verification exits 1.

Use `git diff broken main -- total.go` to see the fix. Run `git switch main`
and `sdlc verify --ci` to see the passing JSON report. Both branches use the
same tests and policy. See `INTENT.md` for a follow-up exercise on `main`.

In Codex, use `$sdlc-intent` to refine the bulk discount in `INTENT.md`.
After reviewing and accepting it, use `$sdlc-spec` to draft `SPEC.md`.
Review that document before using `$sdlc-plan` to draft `PLAN.md`.
The three skills and their templates are tracked under `.agents/skills`.
EOF
cat > INTENT.md <<'EOF'
# Add a bulk discount

Keep `Total` unchanged. Add `BulkTotal(price, quantity int) int` to the pricing
package. For ten or more items, discount the total by 10%, rounding the
discount down to whole cents. Test quantities just below and at the threshold,
and a case where the discount includes a fraction of a cent.
EOF

sample_git add -- .agents/skills .sdlc/config.json README.md INTENT.md go.mod total.go total_test.go
sample_git commit -qm "Demonstrate the incorrect order total"
sample_git branch broken
cp "$fixtures/pricing/total.go" total.go
sample_git commit -qm "Multiply the unit price by the quantity" -- total.go

printf '%s\n' "$repo"
trap - EXIT
