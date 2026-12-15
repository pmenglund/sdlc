package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestCandidateBoundary(t *testing.T) {
	ctx := t.Context()
	base, candidate := t.TempDir(), filepath.Join(t.TempDir(), "candidate")
	protected := []string{"x/original_test.go", ".sdlc/config.json", ".github/workflows/run.yml", ".agents/tool", ".codex/config.toml", "acceptance/test", "e2e/test"}
	for _, name := range protected {
		write(t, base, name, "original")
	}
	write(t, base, "x/a.go", "implementation")
	before, err := Candidate(ctx, base, candidate, 1024)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range protected {
		if _, err := os.Lstat(filepath.Join(candidate, name)); !os.IsNotExist(err) {
			t.Fatalf("%s copied to candidate", name)
		}
	}
	write(t, candidate, "x/new_test.go", "extra")
	dest := t.TempDir()
	after, err := Assemble(ctx, base, candidate, dest, 1024)
	if err != nil || after == before {
		t.Fatalf("assemble %s %s %v", before, after, err)
	}
	if d, err := Digest(ctx, candidate, 1024); err != nil || d != after {
		t.Fatal("digest does not identify the candidate")
	}
	for _, name := range protected {
		if b, err := os.ReadFile(filepath.Join(dest, name)); err != nil || string(b) != "original" {
			t.Fatalf("lost original %s", name)
		}
		write(t, candidate, name, "override")
		if _, err := Assemble(ctx, base, candidate, t.TempDir(), 1024); err == nil {
			t.Fatalf("allowed replacement of %s", name)
		}
		if err := os.Remove(filepath.Join(candidate, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidTree(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	write(t, dir, "INTENT.md", "test")
	if _, err := Digest(ctx, dir, 3); !errors.Is(err, ErrSize) {
		t.Fatalf("size limit: %v", err)
	}
	for _, path := range []string{"../INTENT.md", "/absolute", "a/../INTENT.md", "missing"} {
		if _, err := Intent(dir, path); err == nil {
			t.Fatalf("allowed %q", path)
		}
	}
	if err := os.Symlink("INTENT.md", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := Digest(ctx, dir, 1024); err == nil {
		t.Fatal("accepted symlink")
	}
	if _, err := Intent(dir, "link"); err == nil {
		t.Fatal("read linked intent")
	}
}

func TestSnapshotPinsBytes(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	write(t, root, "tracked", "first")
	for _, args := range [][]string{{"init", "-q"}, {"add", "tracked"}, {"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "initial"}} {
		if _, err := git(ctx, root, args...); err != nil {
			t.Fatal(err)
		}
	}
	rev, err := Revision(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	write(t, root, "tracked", "change")
	if _, err := Revision(ctx, root); err == nil {
		t.Fatal("accepted dirty project")
	}
	if err := Snapshot(ctx, root, rev, filepath.Join(t.TempDir(), "source"), 100); err == nil {
		t.Fatal("copied uncommitted bytes")
	}
}
