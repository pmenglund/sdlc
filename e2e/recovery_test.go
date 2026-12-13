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
	"time"
)

// Pause only the local test double, after it has consumed its input and
// recorded the dispatch. Observe the real CLI concurrently from another process.
func TestWorkflowInterruption(t *testing.T) {
	for _, action := range []string{"cancel", "crash"} {
		t.Run(action, func(t *testing.T) {
			f := planWorkflow(t, "changed")
			script := filepath.Join(f.p.path, "codex")
			delay := "10"
			if action == "crash" {
				delay = "1"
			}
			fake := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'codex-cli 0.172.0-alpha.2'; exit 0; fi\n" +
				"/bin/cat >/dev/null\nprintf 'dispatch\\nvalidated\\n' > \"${0%/*}/calls\"\nexec /bin/sleep " + delay + "\n"
			if err := os.WriteFile(script, []byte(fake), 0700); err != nil {
				t.Fatal(err)
			}
			cmd := f.p.command(t, binary, "run", "--id", "checkout", "--state-dir", f.dir, "--format=json")
			var out output
			cmd.Stdout = &out
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					_ = cmd.Process.Kill()
					_ = cmd.Wait()
				}
			}()
			deadline := time.Now().Add(30 * time.Second)
			for {
				if data, _ := os.ReadFile(f.log); strings.Contains(string(data), "validated") {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("backend did not start")
				}
				time.Sleep(10 * time.Millisecond)
			}
			if action == "crash" {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
				if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != -1 {
					t.Fatalf("expected signal death, got %v", err)
				}
				f.expect(t, 0, "passed", "IMPLEMENTING", 1, "status")
				f.expect(t, 3, "blocked", "BLOCKED", 1, "resume")
				f.checkReason(t, "unknown_effect_outcome")
			} else {
				f.expect(t, 0, "passed", "IMPLEMENTING", 1, "status")
				f.p.run(t, 2, "error", "resume", "--id", "checkout", "--state-dir", f.dir)
				f.expect(t, 0, "passed", "CANCELLED", 1, "cancel")
				if err := cmd.Wait(); err == nil || cmd.ProcessState.ExitCode() != 130 {
					t.Fatalf("expected cancellation, got %v: %s", err, out.text.String())
				}
				f.checkReason(t, "cancelled")
			}
			f.p.run(t, 2, "error", "resume", "--id", "checkout", "--state-dir", f.dir)
		})
	}
}

func (f workflowFixture) checkReason(t *testing.T, want string) {
	t.Helper()
	out := f.p.tool(t, binary, "status", "--id", "checkout", "--state-dir", f.dir, "--format=json")
	var result struct {
		Workflow struct {
			Reason string `json:"reason"`
		} `json:"workflow"`
	}
	if err := json.Unmarshal([]byte(out), &result); err != nil || result.Workflow.Reason != want {
		t.Fatalf("expected reason %s, got %s (%v)", want, out, err)
	}
}

func TestWorkflowDrift(t *testing.T) {
	for _, target := range []string{"candidate", "source", "project"} {
		t.Run(target, func(t *testing.T) {
			f := planWorkflow(t, "changed")
			f.expect(t, 0, "passed", "IMPLEMENTING", 0, "run", "--step")
			if target == "project" {
				f.p.git(t, "commit", "--allow-empty", "-m", "Advance the project revision")
				f.p.run(t, 3, "blocked", "resume", "--id", "checkout", "--state-dir", f.dir)
			} else {
				path := filepath.Join(f.dir, "checkout", target, "main.go")
				if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
				f.expect(t, 3, "blocked", "BLOCKED", 0, "resume")
			}
			f.checkReason(t, "snapshot_changed")
		})
	}
}

func TestWorkflowRepair(t *testing.T) {
	f := planWorkflow(t, "violation")
	f.expect(t, 0, "passed", "IMPLEMENTING", 0, "run", "--step")
	f.expect(t, 0, "passed", "VERIFYING", 1, "resume", "--step")
	f.expect(t, 0, "passed", "IMPLEMENTING", 1, "resume", "--step")
	writeFakeCodex(t, f.p.path, "changed")
	f.expect(t, 4, "pending", "AWAITING_APPROVAL", 2, "resume")
}

func TestWorkflowBadBaseline(t *testing.T) {
	f := planWorkflow(t, "changed")
	f.p.write(t, "main.go", wrongTotalSource(t, appSource))
	f.p.git(t, "commit", "-am", "Already failing")
	f.revision = strings.TrimSpace(f.p.git(t, "rev-parse", "HEAD"))
	f.dir = filepath.Join(t.TempDir(), "state")
	f.expect(t, 0, "passed", "INITIALIZED", 0, "plan")
	f.expect(t, 3, "blocked", "BLOCKED", 0, "run")
	f.checkReason(t, "baseline_failed")
}

func TestWorkflowBudget(t *testing.T) {
	for _, tc := range []struct {
		reason   string
		attempts int
		flags    []string
	}{
		{"deadline", 0, []string{"--timeout=1ns"}},
		{"history_budget", 0, []string{"--max-history-events=4"}},
		{"budget", 1, []string{"--max-tokens=14"}},
		{"budget", 1, []string{"--usd-per-million=1000", "--max-cost-usd=0.01"}},
	} {
		t.Run(tc.flags[0], func(t *testing.T) {
			f := planWorkflow(t, "violation")
			f.dir = filepath.Join(t.TempDir(), "state")
			f.expect(t, 0, "passed", "INITIALIZED", 0, "plan", tc.flags...)
			f.expect(t, 1, "failed", "FAILED", tc.attempts, "run")
			f.checkReason(t, tc.reason)
		})
	}
}

func TestWorkflowWithSuite(t *testing.T) {
	f := planWorkflow(t, "changed")
	dir := gateDirectory(t)
	spec := gateInput(t, dir, "spec.json", strings.Replace(strings.Replace(pricingSpec, "128", "375", 1), `"id": "PRICE-1"`, `"id": "PRICE-1", "mode":"preserve"`, 1))
	suite := filepath.Join(dir, "suite.json")
	f.p.run(t, 0, "passed", "generate", "--spec", spec, "--out", suite)
	data, err := os.ReadFile(suite)
	if err != nil {
		t.Fatal(err)
	}
	pin := fmt.Sprintf("%x", sha256.Sum256(data))
	for _, tamper := range []bool{false, true} {
		f.dir = filepath.Join(t.TempDir(), "state")
		if err := os.WriteFile(f.log, nil, 0600); err != nil {
			t.Fatal(err)
		}
		f.expect(t, 0, "passed", "INITIALIZED", 0, "plan", "--suite", suite, "--digest", pin)
		f.expect(t, 0, "passed", "IMPLEMENTING", 0, "run", "--step")
		if tamper {
			if err := os.WriteFile(suite, append(data, ' '), 0600); err != nil {
				t.Fatal(err)
			}
			f.expect(t, 3, "blocked", "BLOCKED", 0, "resume")
		} else {
			f.expect(t, 4, "pending", "AWAITING_APPROVAL", 1, "resume")
			report := f.p.tool(t, binary, "status", "--id", "checkout", "--state-dir", f.dir, "--format=json")
			if strings.Count(report, `"independent":`) != 2 {
				t.Fatalf("missing observations %s", report)
			}
		}
	}
}
