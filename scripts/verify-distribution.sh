#!/usr/bin/env bash
# Consume an independently supplied version and commit. Offline mode is
# restricted to release candidates and cannot qualify a stable release.
set -euo pipefail
version=$1
commit=$2
dir=$3
mode=${4:-published}
[[ $commit =~ ^[0-9a-f]{40}$ && $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-rc\.[1-9][0-9]*)?$ ]]
cd "$dir"
assets=(build.json "sdlc-$version-linux-amd64.tar.gz" "sdlc-$version-linux-arm64.tar.gz")
for asset in SHA256SUMS "${assets[@]}"; do
  [[ -f $asset && ! -L $asset ]]
  case $mode in
    published)
      gh attestation verify "$asset" --repo pmenglund/sdlc \
        --signer-workflow pmenglund/sdlc/.github/workflows/release.yml \
        --source-ref refs/heads/main --source-digest "$commit" ;;
    offline-rc) [[ $version == *-rc.* ]] ;;
    *) exit 2 ;;
  esac
done
sha256sum "${assets[@]}" | cmp SHA256SUMS -
jq -e --arg version "$version" --arg commit "$commit" --arg mode "$mode" '
  .version==$version and .source_revision==$commit and .go=="go1.27.5" and
  .os=="linux" and .cgo==false and ($mode=="offline-rc" or .dirty==false)
' build.json >/dev/null
for arch in amd64 arm64; do
  archive="sdlc-$version-linux-$arch.tar.gz"
  [[ $(tar -tzf "$archive") == $'LICENSE\nsdlc' ]]
  actual=$(tar -xOzf "$archive" sdlc | sha256sum | cut -d' ' -f1)
  [[ "$actual" == $(jq -r --arg arch "$arch" '.binary_sha256[$arch]' build.json) ]]
done
echo "Verified $version at $commit ($mode)"
