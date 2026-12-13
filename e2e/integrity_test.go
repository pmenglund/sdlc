//go:build darwin || linux

package e2e_test

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRepositoryIntegrity(t *testing.T) {
	for _, state := range []string{"clean", "modified"} {
		t.Run(state, func(t *testing.T) {
			p := newProject(t)
			p.run(t, 0, "passed", "init")

			// An ordinary rebuild would replace this stripped binary with
			// different bytes, even when the source is unchanged.
			p.goTool(t, "build", "-ldflags=-s", "-o", "checkout", ".")
			p.git(t, "add", "--", "go.mod", "main.go", "main_test.go", policyPath, "checkout")
			p.git(t, "commit", "-m", "Record the initial checkout")
			status := func() string {
				return p.git(t, "status", "--porcelain=v1", "--untracked-files=all")
			}

			failure := ""
			if state == "modified" {
				p.verify(t, "")
				if got := status(); got != "" {
					t.Fatalf("healthy baseline changed Git status to %q", got)
				}
				p.write(t, "main.go", wrongTotalSource(t, p.read(t, "main.go")))
				failure = "unit"
			}
			before := worktree(t, p.root)
			if executable := before["checkout"]; executable.mode&0111 == 0 {
				t.Fatal("fixture lacks an existing checkout executable")
			}
			porcelain := status()
			if (porcelain == "") != (state == "clean") {
				t.Fatalf("unexpected %s baseline status %q", state, porcelain)
			}
			// Require the same ordered outcomes on both runs. Durations may vary.
			for run := 1; run <= 2; run++ {
				p.verify(t, failure)
				after := worktree(t, p.root)
				for path, original := range before {
					if current, exists := after[path]; !exists || current != original {
						t.Errorf("run %d changed or removed %q", run, path)
					}
				}
				for path := range after {
					if _, exists := before[path]; !exists {
						t.Errorf("run %d created %q", run, path)
					}
				}
				if got := status(); got != porcelain {
					t.Errorf("run %d changed Git status from %q to %q", run, porcelain, got)
				}
			}
		})
	}
}

type treeEntry struct {
	mode   fs.FileMode
	digest [sha256.Size]byte
}

// Include ignored files and empty directories. Git maintains its own metadata.
func worktree(t *testing.T, root string) map[string]treeEntry {
	t.Helper()
	entries := make(map[string]treeEntry)
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == filepath.Join(root, ".git") {
			return filepath.SkipDir
		}
		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		entry := treeEntry{mode: info.Mode()}
		if entry.mode.IsRegular() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			entry.digest = sha256.Sum256(data)
		} else if !entry.mode.IsDir() {
			return fmt.Errorf("unexpected entry %q with mode %s", name, entry.mode)
		}
		entries[name] = entry
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return entries
}
