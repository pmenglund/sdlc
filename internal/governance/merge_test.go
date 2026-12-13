package governance

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectRedirectedMerge(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "target.git")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Env = []string{"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_DIR=" + repo, "GIT_AUTHOR_NAME=Trial", "GIT_AUTHOR_EMAIL=test@example.invalid", "GIT_COMMITTER_NAME=Trial", "GIT_COMMITTER_EMAIL=test@example.invalid"}
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "--bare", "-q", repo)
	tree := git("mktree")
	base := git("commit-tree", tree, "-m", "base")
	head := git("commit-tree", tree, "-p", base, "-m", "next")
	git("update-ref", "refs/heads/other", base)
	git("symbolic-ref", "refs/heads/trial", "refs/heads/other")
	gate := Gate{Base: base, Revision: head}
	if err := gate.advance(t.Context(), Merge{Enabled: true, Bare: repo, Branch: "trial"}); err == nil {
		t.Fatal("accepted indirect ref")
	}
	if git("rev-parse", "refs/heads/other") != base || git("symbolic-ref", "refs/heads/trial") != "refs/heads/other" {
		t.Fatal("mutated unauthorized ref")
	}
}
