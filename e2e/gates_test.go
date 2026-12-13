//go:build linux

package e2e_test

import (
	"crypto/sha256"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pricingSpec = `{
  "version": 1,
  "requirements": [{
    "id": "PRICE-1",
    "description": "Print the price of three items at 125 cents each.",
    "source": "intent.md",
    "risk": "R1",
    "cases": [{"id":"total","args":[],"stdout":"375\n","baseline_stdout":"128\n"}]
  }]
}`

func TestGateCheck(t *testing.T) {
	for _, scenario := range []string{"repaired", "wrong-candidate", "wrong-baseline", "wrong-digest", "wrong-revision"} {
		t.Run(scenario, func(t *testing.T) {
			p := gateProject(t)
			p.write(t, "main.go", wrongTotalSource(t, appSource))
			base := commitGateProject(t, p, "Add the price and quantity by mistake")
			if got := p.goTool(t, "run", "."); got != "128\n" {
				t.Fatalf("baseline stdout = %q, want 128", got)
			}

			// Freeze the external observations before introducing the repair.
			spec := pricingSpec
			if scenario == "wrong-baseline" {
				spec = strings.Replace(spec, "128", "127", 1)
			}
			dir := gateDirectory(t)
			input := gateInput(t, dir, "spec.json", spec)
			suite := filepath.Join(dir, "suite.json")
			p.run(t, 0, "passed", "generate", "--spec", input, "--out", suite)
			data, err := os.ReadFile(suite)
			if err != nil || len(data) == 0 {
				t.Fatalf("expected nonempty external suite: %v", err)
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(data))

			source, want := appSource, "375\n"
			if scenario == "wrong-candidate" {
				// Repair the function under test but pass it the wrong quantity.
				source = strings.Replace(source, "total(125, 3)", "total(125, 2)", 1)
				want = "250\n"
			}
			p.write(t, "main.go", source)
			revision := commitGateProject(t, p, "Multiply the price and quantity")
			p.goTool(t, "test", "-count=1", "./...")
			if got := p.goTool(t, "run", "."); got != want {
				t.Fatalf("candidate stdout = %q, want %q", got, want)
			}

			switch scenario {
			case "wrong-digest":
				digest = fmt.Sprintf("%x", sha256.Sum256([]byte("different suite")))
			case "wrong-revision":
				// The requested revision exists and works, but is no longer HEAD.
				p.write(t, "README.md", "Updated documentation.\n")
				commitGateProject(t, p, "Advance HEAD after verification inputs were chosen")
			}
			args := []string{"check", "--suite", suite, "--digest", digest, "--base", base, "--revision", revision}
			switch scenario {
			case "wrong-candidate", "wrong-baseline":
				p.run(t, 1, "failed", args...)
			case "wrong-digest", "wrong-revision":
				p.run(t, 3, "blocked", args...)
			default:
				e := gateResult(t, p, args...).Evidence
				if e.Base != base || e.Revision != revision || e.SuiteDigest != digest || e.Verified != 1 {
					t.Fatalf("expected one verified requirement bound to both commits and the external suite, got %+v", e)
				}
			}
			if changes := p.git(t, "status", "--porcelain=v1", "--untracked-files=all"); changes != "" {
				t.Fatalf("checking revisions changed the checkout: %s", changes)
			}
		})
	}
}

func TestGateMissingVerification(t *testing.T) {
	p := gateProject(t)
	commitGateProject(t, p, "Record the application")
	dir := gateDirectory(t)
	spec := strings.Replace(pricingSpec, `[{"id":"total","args":[],"stdout":"375\n","baseline_stdout":"128\n"}]`, "[]", 1)
	input := gateInput(t, dir, "spec.json", spec)
	p.run(t, 2, "error", "generate", "--spec", input, "--out", filepath.Join(dir, "suite.json"))
}

func TestGateArchitecture(t *testing.T) {
	for _, tc := range []struct {
		path, status string
		code         int
	}{
		{"internal/transport/client", "failed", 1},
		{"internal/transporter/client", "passed", 0},
	} {
		t.Run(tc.path, func(t *testing.T) {
			p := gateProject(t)
			if err := os.MkdirAll(filepath.Join(p.root, tc.path), 0700); err != nil {
				t.Fatal(err)
			}
			p.write(t, filepath.Join(tc.path, "client.go"), "package client\n\nconst Name = \"orders\"\n")
			p.write(t, "dependency.go", fmt.Sprintf("package main\n\nimport \"example.org/checkout/%s\"\n\nvar _ = client.Name\n", tc.path))
			commitGateProject(t, p, "Use a local client")
			p.goTool(t, "test", "-count=1", "./...")
			rules := gateInput(t, gateDirectory(t), "rules.json", `{"version":1,"rules":[{"package":".","forbid_imports":["internal/transport/..."]}]}`)
			p.run(t, tc.code, tc.status, "architecture", "--rules", rules)
		})
	}
}

func TestGateRisk(t *testing.T) {
	p := gateProject(t)
	base := commitGateProject(t, p, "Record the application")
	if err := os.MkdirAll(filepath.Join(p.root, ".github", "workflows"), 0700); err != nil {
		t.Fatal(err)
	}
	p.write(t, ".github/workflows/check.yml", `name: Check
on: [push]
jobs:
  verify:
    runs-on: ubuntu-latest
    steps:
      - run: go version
`)
	head := commitGateProject(t, p, "Add a verification workflow")
	if got := gateResult(t, p, "risk", "--base", base, "--revision", head).Risk; got != "R3" {
		t.Fatalf("workflow change classified as %q, want R3", got)
	}
}

func TestGateReport(t *testing.T) {
	f := planWorkflow(t, "violation")
	f.expect(t, 1, "failed", "FAILED", 2, "run")
	m := gateResult(t, f.p, "report", "--id", "checkout", "--state-dir", f.dir).Metrics
	// Each session has 10 input tokens (including two cached) and 4 output.
	if m.Attempts != 2 || m.Tokens != 28 || m.Accepted == nil || *m.Accepted != 0 || m.CostPerAcceptance != nil {
		t.Fatalf("expected two attempts, 28 tokens, zero acceptances and undefined cost per acceptance, got %+v", m)
	}
	f.expect(t, 0, "passed", "FAILED", 2, "status")
}

func gateProject(t *testing.T) project {
	t.Helper()
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	p.write(t, "intent.md", "Print the price of three items at 125 cents each.\n")
	return p
}

func commitGateProject(t *testing.T, p project, message string) string {
	t.Helper()
	p.git(t, "add", ".")
	p.git(t, "commit", "-m", message)
	return strings.TrimSpace(p.git(t, "rev-parse", "HEAD"))
}

func gateDirectory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func gateInput(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type gateResponse struct {
	SchemaVersion int    `json:"schema_version"`
	Command       string `json:"command"`
	Status        string `json:"status"`
	Risk          string `json:"risk"`
	Evidence      struct {
		Revision    string `json:"revision"`
		Base        string `json:"base"`
		SuiteDigest string `json:"suite_digest"`
		Verified    int    `json:"verified"`
	} `json:"evidence"`
	Metrics struct {
		Attempts          int      `json:"attempts"`
		Tokens            int      `json:"tokens"`
		Accepted          *int     `json:"accepted"`
		CostPerAcceptance *float64 `json:"cost_per_acceptance_usd"`
	} `json:"metrics"`
}

func gateResult(t *testing.T, p project, args ...string) gateResponse {
	t.Helper()
	out := p.tool(t, binary, append(args, "--format=json")...)
	var r gateResponse
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("invalid %s result: %v\n%s", args[0], err, out)
	}
	if r.SchemaVersion != 1 || r.Command != args[0] || r.Status != "passed" {
		t.Fatalf("expected successful %s result, got %s", args[0], out)
	}
	return r
}
