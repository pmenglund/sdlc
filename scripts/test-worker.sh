#!/usr/bin/env bash
# Run in an isolated Linux builder with local Docker. No model or network.
set -euo pipefail
umask 077
cd "$(git rev-parse --show-toplevel)"
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
image=$1
export GOWORK=off GOTOOLCHAIN=local GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null
tool="$scratch/sdlc"
go build -trimpath -buildvcs=false -o "$tool" ./cmd/sdlc
mkdir "$scratch/project"
cd "$scratch/project"
git init -q
go mod init example.org/demo
"$tool" init
cat > demo.go <<'GO'
package demo

func add(a,b int) int {return a + b}
GO
cat > demo_test.go <<'GO'
package demo

import (
 "net"
 "os"
 "testing"
)

func TestBoundary(t *testing.T) {
 if os.Getuid()!=65532 || os.Getenv("SDLC_GITHUB_TOKEN")!="" || os.Getenv("CODEX_HOME")!=""{t.Fatal("unexpected identity or credentials")}
 if _,err:=os.Stat("/var/run/docker.sock");!os.IsNotExist(err){t.Fatal("container runtime exposed")}
 if _,err:=os.Stat(".git");!os.IsNotExist(err){t.Fatal("Git metadata exposed")}
 interfaces,err:=net.Interfaces()
 if err!=nil{t.Fatal(err)}
 for _,i:=range interfaces{if i.Flags&net.FlagLoopback==0{t.Fatal("network interface exposed")}}
 if add(3,5)!=8{t.Fatal("incorrect sum")}
}
GO
gofmt -w demo*.go
commit_snapshot() {
  git add .
  git -c user.name=Trial -c user.email=trial@example.invalid commit -qm "$1"
}
commit_snapshot baseline
export SDLC_GITHUB_TOKEN=synthetic CODEX_HOME=/nonexistent
"$tool" worker --image "$image" --format=json > "$scratch/pass"
jq -e '.status=="passed" and [.checks[].name]==["formatting","build","vet","unit"] and all(.checks[]; .status=="passed")' "$scratch/pass"
sed -i 's/a + b/a - b/' demo.go
commit_snapshot defect
code=0
"$tool" worker --image "$image" --format=json > "$scratch/fail" || code=$?
[[ "$code" == 1 ]]
jq -e '.status=="failed" and .checks[3].status=="failed"' "$scratch/fail"
[[ -z $(git status --porcelain) ]]
echo "Worker enforced the offline boundary and rejected a defective candidate"
