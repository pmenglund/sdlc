//go:build darwin || linux

package e2e_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func healthyProject(t *testing.T) project {
	t.Helper()
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	p.verify(t, "")
	return p
}

func TestGoViolations(t *testing.T) {
	for _, tc := range []struct{ gate, source, diagnostic string }{
		{"formatting", "package main\nvar  x=1\n", "defect.go"},
		{"build", "package main\n\nvar x = missingSymbol\n", "undefined: missingSymbol"},
		{"vet", `package main

import "fmt"

func show() { fmt.Printf("%d", "one") }
`, "format %d"},
	} {
		t.Run(tc.gate, func(t *testing.T) {
			p := healthyProject(t)
			p.write(t, "defect.go", tc.source)
			if diag := p.verify(t, tc.gate); !strings.Contains(diag, tc.diagnostic) {
				t.Fatalf("missing %q diagnostic in %q", tc.diagnostic, diag)
			}
			if p.read(t, "defect.go") != tc.source {
				t.Fatal("verification modified defective input")
			}
			ci := p.run(t, 1, "failed", "verify", "--ci")
			ci.assertChecks(t, coreChecks(), tc.gate)
			if strings.Contains(ci.stderr, tc.diagnostic) {
				t.Fatalf("CI leaked child output: %q", ci.stderr)
			}
		})
	}
}

func TestRaceViolation(t *testing.T) {
	p := healthyProject(t)
	p.write(t, policyPath, `{"version":1,"required":["formatting","build","vet","unit","race"],"timeout_seconds":120}`)
	names := append(coreChecks(), "race")
	p.run(t, 0, "passed", "doctor").assertChecks(t, []string{"go", "gofmt", "cgo"}, "")
	p.run(t, 0, "passed", "verify", "--ci").assertChecks(t, names, "")

	// The same test runs in both unit and race. Only the detector should object.
	p.write(t, "counter_test.go", `package main

import (
	"sync"
	"testing"
)

func TestConcurrentIncrement(t *testing.T) {
	var wg sync.WaitGroup
	n := 0
	wg.Go(func() { n++ })
	wg.Go(func() { n++ })
	wg.Wait()
}
`)
	r := p.run(t, 1, "failed", "verify")
	r.assertChecks(t, names, "race")
	if !strings.Contains(r.stderr, "WARNING: DATA RACE") || !strings.Contains(r.stderr, "TestConcurrentIncrement") {
		t.Fatalf("expected an observed data race, got %q", r.stderr)
	}
}

func TestPolicyFailures(t *testing.T) {
	for _, tc := range []struct{ name, policy string }{
		{"malformed", `{"version":`},
		{"missing-unit", `{"version":1,"required":["formatting","build","vet"],"timeout_seconds":120}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := healthyProject(t)
			p.write(t, policyPath, tc.policy)
			for _, command := range []string{"doctor", "verify"} {
				r := p.run(t, 2, "error", command)
				if len(r.Checks) != 0 || !strings.Contains(r.stderr, policyPath) {
					t.Fatalf("expected a configuration error before checks: %+v", r)
				}
			}
		})
	}
	t.Run("second-init", func(t *testing.T) {
		p := healthyProject(t)
		const custom = `{"version":1,"required":["formatting","build","vet","unit"],"timeout_seconds":90}`
		p.write(t, policyPath, custom)
		p.run(t, 2, "error", "init")
		if p.read(t, policyPath) != custom {
			t.Fatal("second init changed the policy")
		}
		p.verify(t, "")
	})
}

func TestMissingTool(t *testing.T) {
	for _, tc := range []struct{ missing, keep, gate string }{
		{"go", "gofmt", "build"},
		{"gofmt", "go", "formatting"},
	} {
		t.Run(tc.missing, func(t *testing.T) {
			p := healthyProject(t)
			// Restrict only the CLI's PATH. The one available tool is real.
			keep, err := exec.LookPath(tc.keep)
			if err != nil {
				t.Fatal(err)
			}
			p.path = t.TempDir()
			if err := os.Symlink(keep, filepath.Join(p.path, tc.keep)); err != nil {
				t.Fatal(err)
			}
			doctor := p.run(t, 3, "error", "doctor")
			doctor.assertChecks(t, []string{"go", "gofmt"}, tc.missing)
			verify := p.run(t, 3, "error", "verify")
			verify.assertChecks(t, coreChecks(), tc.gate)
			for _, r := range []report{doctor, verify} {
				if !strings.Contains(r.stderr, tc.missing+" unavailable") {
					t.Fatalf("expected missing %s diagnostic, got %q", tc.missing, r.stderr)
				}
			}
		})
	}
}
