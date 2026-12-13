//go:build darwin || linux

package acceptance_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// P1-004. Verification of a command should leave local build artifacts alone.
func TestSingleMain(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "sdlc")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/sdlc")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("cannot build CLI: %v\n%s", err, out)
	}

	for _, scenario := range []string{"absent", "existing", "unusable-vcs"} {
		t.Run(scenario, func(t *testing.T) {
			p := project{binary: binary, root: t.TempDir(), path: os.Getenv("PATH")}
			if scenario == "unusable-vcs" {
				// A scratch tree can have an ancestor with stale Git metadata.
				if err := os.Mkdir(filepath.Join(p.root, ".git"), 0700); err != nil {
					t.Fatal(err)
				}
				p.root = filepath.Join(p.root, "scratch")
			} else {
				// The standalone module requires only the Go toolchain.
				p.tools(t, nil)
			}
			p.write(t, "go.mod", "module example.org/receipt\n\ngo 1.27.0\n")
			p.write(t, "main.go", "package main\n\nfunc main() {}\n")
			p.write(t, configFile, defaults)

			var previous []byte
			if scenario == "existing" {
				// Use a genuine executable so the Go driver sees a replaceable output.
				data, err := os.ReadFile(binary)
				if err != nil {
					t.Fatal(err)
				}
				previous = data
				if err := os.WriteFile(filepath.Join(p.root, "receipt"), previous, 0700); err != nil {
					t.Fatal(err)
				}
			}
			p.json(t, 0, "passed", "verify", "--ci").check(t, "", "")
			if scenario == "existing" {
				if !bytes.Equal(p.read(t, "receipt"), previous) {
					t.Error("verification overwrote the existing receipt file")
				}
			} else if _, err := os.Lstat(filepath.Join(p.root, "receipt")); !os.IsNotExist(err) {
				t.Errorf("expected no receipt binary after verification, stat error = %v", err)
			}
		})
	}
}
