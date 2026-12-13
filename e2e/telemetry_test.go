//go:build darwin || linux

package e2e_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// P1-005, P1-007. Check the Go tool's actual mode from a downstream test.
// An environment variable alone does not establish that telemetry is disabled.
func TestGoTelemetryIsolation(t *testing.T) {
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	p.verify(t, "")

	// Keep writes made during fixture setup separate from the operator's home.
	p.home, p.tmp = t.TempDir(), t.TempDir()
	config := filepath.Join(p.home, ".config")
	if runtime.GOOS == "darwin" {
		config = filepath.Join(p.home, "Library", "Application Support")
	}
	dir := filepath.Join(config, "go", "telemetry")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mode"), []byte("local 2024-01-01\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := worktree(t, p.home)
	p.write(t, "telemetry_test.go", `package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestToolTelemetry(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "env", "GOTELEMETRY").Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(out)); got != "off" {
		t.Fatalf("go env GOTELEMETRY = %s, want off", got)
	}
}
`)

	// Non-CI JSON includes the failed assertion on stderr if the mode regresses.
	p.run(t, 0, "passed", "verify").assertChecks(t, coreChecks(), "")
	p.run(t, 0, "passed", "doctor").assertChecks(t, []string{"go", "gofmt"}, "")
	if !maps.Equal(before, worktree(t, p.home)) {
		t.Error("verification changed the operator's home")
	}
	if files, err := os.ReadDir(p.tmp); err != nil || len(files) != 0 {
		t.Errorf("expected an empty TMPDIR, got %v (error %v)", files, err)
	}
}
