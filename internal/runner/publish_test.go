package runner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchPublication(t *testing.T) {
	root := t.TempDir()
	tools := t.TempDir()
	t.Chdir(root)
	real, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	local := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), real, append([]string{"-c", "user.name=Trial", "-c", "user.email=trial@example.invalid"}, args...)...)
		cmd.Env = []string{"HOME=" + tools, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "PATH=/usr/bin:/bin"}
		raw, err := cmd.Output()
		if err != nil {
			t.Fatal(args, err)
		}
		return strings.TrimSpace(string(raw))
	}
	bare := filepath.Join(tools, "remote.git")
	local("init", "--bare", bare)
	local("init", "-q")
	local("commit", "--allow-empty", "-m", "base")
	first := local("rev-parse", "HEAD")
	// Apple's developer tool shims locate Git by the executable's basename.
	if err := os.Mkdir(filepath.Join(tools, "real"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, filepath.Join(tools, "real", "git")); err != nil {
		t.Fatal(err)
	}
	// Only the destination is substituted. Real Git applies the lease and
	// transfers objects locally. No request can reach the hosted service.
	script := `#!/bin/sh
set -eu
path=$(dirname "$0")
[ -z "${SDLC_GITHUB_TOKEN-}" ]
case "$1" in
  init|fetch)
    [ -z "${GIT_CONFIG_VALUE_0-}" ]
    exec "$path/real/git" "$@" ;;
  push)
    [ "$3" = https://github.com/fixture/project.git ]
    [ "$2" = --force-with-lease=refs/heads/sdlc/task: ]
    [ -n "$GIT_CONFIG_VALUE_0" ]
    [ "$GIT_CONFIG_VALUE_1" = false ]
    [ "$#" -eq 4 ]
    exec "$path/real/git" push "$2" "$path/remote.git" "$4" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(tools, "git"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+":/usr/bin:/bin")
	t.Setenv("SDLC_GITHUB_TOKEN", "synthetic")
	if err := PublishBranch(t.Context(), "fixture/project", "sdlc/task", first); err != nil {
		t.Fatal(err)
	}
	local("commit", "--allow-empty", "-m", "next")
	head := local("rev-parse", "HEAD")
	if PublishBranch(t.Context(), "fixture/project", "sdlc/task", head) == nil {
		t.Fatal("existing remote branch overwritten")
	}
	if local("-C", bare, "rev-parse", "refs/heads/sdlc/task") != first {
		t.Fatal("remote changed")
	}
	if PublishBranch(t.Context(), "fixture/project", "main", head) == nil {
		t.Fatal("permitted direct main write")
	}
}
