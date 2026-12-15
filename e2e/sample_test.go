//go:build darwin || linux

package e2e_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSampleRepository(t *testing.T) {
	launcher := newProject(t)
	launcher.tmp = filepath.Join(filepath.Dir(launcher.root), "sample projects")
	if err := os.Mkdir(launcher.tmp, 0700); err != nil {
		t.Fatal(err)
	}
	launcher.root = ".."

	assertClean := func(p project) {
		t.Helper()
		if got := p.git(t, "status", "--porcelain", "--untracked-files=all"); got != "" {
			t.Fatalf("unexpected sample changes: %s", got)
		}
	}
	create := func() project {
		t.Helper()
		p := launcher
		out := launcher.tool(t, "./scripts/sample-repo.sh")
		p.root = strings.TrimSuffix(out, "\n")
		rel, err := filepath.Rel(launcher.tmp, p.root)
		if err != nil || !filepath.IsLocal(rel) || rel == "." || strings.Contains(p.root, "\n") {
			t.Fatalf("expected one absolute path under %q, got %q", launcher.tmp, out)
		}
		if got := p.git(t, "rev-parse", "--absolute-git-dir"); got != filepath.Join(p.root, ".git")+"\n" {
			t.Fatalf("expected an independent sample repository, got Git directory %q", got)
		}
		if got := p.git(t, "remote"); got != "" {
			t.Fatalf("unexpected sample remotes: %s", got)
		}
		if got := p.git(t, "branch", "--show-current"); got != "main\n" {
			t.Fatalf("expected sample on main, got %q", got)
		}
		p.git(t, "ls-files", "--error-unmatch", "--", "go.mod", policyPath, "*_test.go")
		if got := p.git(t, "ls-files", "--error-unmatch", "--", "INTENT.md"); got != "INTENT.md\n" {
			t.Fatalf("expected tracked INTENT.md, got %q", got)
		}
		assertClean(p)
		return p
	}

	p := create()
	if second := create(); second.root == p.root {
		t.Fatalf("second invocation reused %q", p.root)
	}
	p.run(t, 0, "passed", "doctor").assertChecks(t, []string{"go", "gofmt"}, "")
	p.verify(t, "")
	assertClean(p)

	p.git(t, "switch", "broken")
	p.git(t, "diff", "--exit-code", "main", "broken", "--", "go.mod", policyPath, "*_test.go")
	if diag := p.verify(t, "unit"); !strings.Contains(diag, "three items at 125 cents cost 128 cents, want 375") {
		t.Fatalf("missing pricing assertion in %q", diag)
	}
	assertClean(p)

	p.git(t, "switch", "main")
	p.verify(t, "")
	assertClean(p)
}

func TestSampleRepositorySetupFailure(t *testing.T) {
	p := newProject(t)
	p.root = ".."
	p.tmp = filepath.Join(p.tmp, "sample projects")
	if err := os.Mkdir(p.tmp, 0700); err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	installToolProbe(t, bin, "git", `: > "$0.called"
exit 41`, false)
	p.path = bin + string(os.PathListSeparator) + p.path

	cmd := p.command(t, "./scripts/sample-repo.sh")
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err == nil || cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("expected nonzero exit on Git failure, got %v: %s", err, diag.text.String())
	}
	if _, err := os.Stat(filepath.Join(bin, "git.called")); err != nil {
		t.Fatalf("Git failure probe was not invoked: %v", err)
	}
	if out.text.Len() != 0 {
		t.Errorf("unexpected stdout on failure: %q", out.text.String())
	}
	entries, err := os.ReadDir(p.tmp)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("setup left temporary files behind: %v", entries)
	}
}
