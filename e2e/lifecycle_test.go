//go:build darwin || linux

package e2e_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Exercise the public commands in order, keeping the same module, tests and
// policy throughout the defect and repair.
func TestFreshRepositoryLifecycle(t *testing.T) {
	p := newProject(t)
	if !strings.Contains(p.root, " ") {
		t.Fatal("the scratch repository path must exercise spaces")
	}
	if got := strings.TrimSpace(p.git(t, "rev-parse", "--show-toplevel")); got != p.root {
		t.Fatalf("Git root = %q, want %q", got, p.root)
	}
	if got := strings.TrimSpace(p.goTool(t, "list", "-m")); got != "example.org/checkout" {
		t.Fatalf("unexpected module %q", got)
	}

	version := p.run(t, 0, "passed", "version").Version
	if got := p.run(t, 0, "passed", "init").Version; got != version {
		t.Fatalf("init reported version %q, want %q", got, version)
	}
	initialPolicy := p.read(t, policyPath)
	var config struct {
		Version        int      `json:"version"`
		Required       []string `json:"required"`
		TimeoutSeconds int      `json:"timeout_seconds"`
	}
	if err := json.Unmarshal([]byte(initialPolicy), &config); err != nil {
		t.Fatal(err)
	}
	want := []string{"formatting", "build", "vet", "unit"}
	if config.Version != 1 || config.TimeoutSeconds != 120 || !slices.Equal(config.Required, want) {
		t.Fatalf("unexpected initial configuration %s", initialPolicy)
	}
	doctor := p.run(t, 0, "passed", "doctor")
	doctor.assertChecks(t, []string{"go", "gofmt"}, "")
	if doctor.Version != version {
		t.Fatalf("doctor reported version %q, want %q", doctor.Version, version)
	}

	original := p.read(t, "main.go")
	tests := p.read(t, "main_test.go")
	p.verify(t, "")
	if got := p.goTool(t, "run", "."); got != "375\n" {
		t.Fatalf("initial checkout printed %q, want 375", got)
	}

	p.write(t, "main.go", wrongTotalSource(t, original))
	diagnostic := p.verify(t, "unit")
	if !strings.Contains(diagnostic, "--- FAIL: TestTotal") || !strings.Contains(diagnostic, "total = 128, want 375") {
		t.Fatalf("missing the expected TestTotal assertion in %q", diagnostic)
	}

	p.write(t, "main.go", original)
	p.verify(t, "")
	if got := p.goTool(t, "run", "."); got != "375\n" {
		t.Fatalf("repaired checkout printed %q, want 375", got)
	}
	if p.read(t, "main_test.go") != tests || p.read(t, policyPath) != initialPolicy {
		t.Fatal("tests or policy changed during the lifecycle")
	}
}

func wrongTotalSource(t *testing.T, source string) string {
	t.Helper()
	const expression = "price * quantity"
	if strings.Count(source, expression) != 1 {
		t.Fatal("expected one total calculation to mutate")
	}
	return strings.Replace(source, expression, "price + quantity", 1)
}
