#!/bin/bash
# For the live synthetic trials only. Inherit the operator's restricted
# service network. No Docker socket, coordinator home or project is mounted.
set -euo pipefail
export PATH=/usr/bin:/bin
exe=$1
expected=$2
shift 2
[[ $exe == /* && -f "$exe" && -x "$exe" && ! -L "$exe" ]]
[[ $expected =~ ^[a-f0-9]{64}$ && $(sha256sum "$exe" | cut -d' ' -f1) == "$expected" ]]
[[ $CODEX_HOME == /* && -d "$CODEX_HOME" && ! -L "$CODEX_HOME" && $(stat -c %a "$CODEX_HOME") == 700 ]]
# A version probe and a single schema-constrained exec are the only callers.
args=("$@")
mounts=()
if [[ $1 == exec ]]; then
  [[ -f calc.go && ! -L calc.go && $(find . -mindepth 1 -printf x) == x ]]
  mounts+=(--bind "$PWD" /work)
  seen=0
  for ((i=1; i < $#; i++)); do
    if [[ ${args[i]} == --output-schema ]]; then
      file=${args[i+1]}
      [[ $seen == 0 && $file == /* && -f $file && ! -L $file ]]
      mounts+=(--ro-bind "$file" /schema.json)
      args[i+1]=/schema.json
      seen=1
    fi
  done
  [[ $seen == 1 ]]
else
  [[ $# == 1 && $1 == --version ]]
  mounts+=(--dir /work)
fi
exec bwrap --die-with-parent --new-session --unshare-user --unshare-pid --unshare-ipc --unshare-uts \
  --clearenv --ro-bind /usr /usr --ro-bind /bin /bin --ro-bind /lib /lib --ro-bind-try /lib64 /lib64 \
  --ro-bind /etc/ssl/certs /etc/ssl/certs --ro-bind /etc/hosts /etc/hosts \
  --ro-bind /etc/resolv.conf /etc/resolv.conf --ro-bind-try /etc/nsswitch.conf /etc/nsswitch.conf \
  --proc /proc --dev /dev --tmpfs /tmp --dir /home/worker --bind "$CODEX_HOME" /login \
  --ro-bind "$exe" /opt/codex --setenv PATH /usr/bin:/bin --setenv HOME /home/worker \
  --setenv CODEX_HOME /login --setenv TMPDIR /tmp "${mounts[@]}" --chdir /work \
  -- /opt/codex "${args[@]}"
