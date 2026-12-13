//go:build linux

package e2e_test

import (
	"crypto/sha256"
	"encoding/json/v2"
	"maps"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhase6ContractExport(t *testing.T) {
	f := planWorkflow(t, "changed")
	f.expect(t, 4, "pending", "AWAITING_APPROVAL", 1, "run")
	original := worktree(t, f.p.root)
	out := filepath.Join(gateDirectory(t), "candidate snapshot")
	f.p.run(t, 0, "passed", "export", "--id", "checkout", "--state-dir", f.dir, "--out", out)

	if _, err := os.Lstat(filepath.Join(out, ".git")); !os.IsNotExist(err) {
		t.Fatalf("export must omit Git metadata, got stat error %v", err)
	}
	// The original includes main_test.go, .sdlc, .github, acceptance and e2e.
	// All of these were absent from the editable candidate.
	exported := worktree(t, out)
	if len(exported) != len(original) {
		t.Fatalf("export has %d entries, want %d", len(exported), len(original))
	}
	for path, want := range original {
		if path == "main.go" {
			changed := strings.Replace(appSource, "price * quantity", "quantity * price", 1)
			want.digest = sha256.Sum256([]byte(changed))
		}
		got, ok := exported[path]
		if !ok || got.mode.Type() != want.mode.Type() || got.digest != want.digest {
			t.Errorf("missing or incorrect snapshot entry %q", path)
		}
	}

	snapshot := f.p
	snapshot.root = out
	snapshot.goTool(t, "test", "-buildvcs=false", "-count=1", "./...")
	f.expect(t, 0, "passed", "AWAITING_APPROVAL", 1, "status")
	if !maps.Equal(original, worktree(t, f.p.root)) {
		t.Error("export changed the original checkout")
	}
}

func TestPhase6ContractBlockedExport(t *testing.T) {
	for _, reason := range []string{"existing", "unfinished", "failed", "tampered", "dirty"} {
		t.Run(reason, func(t *testing.T) {
			action := "changed"
			if reason == "failed" {
				action = "violation"
			}
			f := planWorkflow(t, action)
			parent := gateDirectory(t)
			out := filepath.Join(parent, "snapshot")
			switch reason {
			case "unfinished":
				f.expect(t, 0, "passed", "IMPLEMENTING", 0, "run", "--step")
			case "failed":
				f.expect(t, 1, "failed", "FAILED", 2, "run")
			default:
				root := f.expect(t, 4, "pending", "AWAITING_APPROVAL", 1, "run")
				switch reason {
				case "existing":
					if err := os.Mkdir(out, 0700); err != nil {
						t.Fatal(err)
					}
					gateInput(t, out, "keep.txt", "existing user content\n")
				case "tampered":
					// The original implementation still passes tests, but it is
					// different from the candidate that reached approval.
					if err := os.WriteFile(filepath.Join(root, "main.go"), []byte(appSource), 0600); err != nil {
						t.Fatal(err)
					}
				case "dirty":
					f.p.write(t, "main.go", appSource+"\n// Uncommitted edit.\n")
				}
			}
			destination := worktree(t, parent)
			original := worktree(t, f.p.root)
			f.p.run(t, 3, "blocked", "export", "--id", "checkout", "--state-dir", f.dir, "--out", out)
			if !maps.Equal(destination, worktree(t, parent)) {
				t.Error("blocked export modified the destination or left a partial snapshot")
			}
			if !maps.Equal(original, worktree(t, f.p.root)) {
				t.Error("blocked export modified the checkout")
			}
		})
	}
}

func TestPhase6ContractBenchmark(t *testing.T) {
	// Leave the original checkout workflow unfinished. Only the explicitly
	// named workflows should contribute to the aggregate.
	f := planWorkflow(t, "violation")
	run := func(t *testing.T, id string, code int, status string) {
		t.Helper()
		f.p.run(t, 0, "passed", "plan", "--id", id, "--state-dir", f.dir,
			"--max-attempts", "2", "--timeout", "2m", "--agent-timeout", "15s",
			"--usd-per-million", "1000", "--usd-per-hour", "1")
		f.p.run(t, code, status, "run", "--id", id, "--state-dir", f.dir)
	}
	run(t, "alpha", 1, "failed")
	writeFakeCodex(t, f.p.path, "changed")
	run(t, "beta", 4, "pending")

	checkPair := func(t *testing.T, ids string, usageKnown bool) {
		t.Helper()
		out := f.p.tool(t, binary, "benchmark", "--state-dir", f.dir, "--ids", ids, "--format=json")
		var result struct {
			Schema    int    `json:"schema_version"`
			Command   string `json:"command"`
			Status    string `json:"status"`
			Benchmark struct {
				Tasks             int      `json:"tasks"`
				Attempts          int      `json:"attempts"`
				Retries           int      `json:"retries"`
				Failed            int      `json:"failed"`
				Pending           int      `json:"pending"`
				Accepted          *int     `json:"accepted"`
				Tokens            *int     `json:"tokens"`
				ModelUSD          *float64 `json:"model_usd"`
				CostPerAcceptance *float64 `json:"cost_per_acceptance_usd"`
			} `json:"benchmark"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		if result.Schema != 1 || result.Command != "benchmark" || result.Status != "passed" {
			t.Fatalf("expected a successful v1 benchmark report: %s", out)
		}
		b := result.Benchmark
		if b.Tasks != 2 || b.Attempts != 3 || b.Retries != 1 || b.Failed != 1 || b.Pending != 1 {
			t.Errorf("expected two tasks, three attempts, one retry, one failure and one pending: %s", out)
		}
		if usageKnown {
			// Ten input tokens (two cached) and four output tokens per attempt.
			if b.Tokens == nil || *b.Tokens != 42 || b.ModelUSD == nil || math.Abs(*b.ModelUSD-0.042) > 1e-9 {
				t.Errorf("expected 42 tokens and $0.042 model cost including failed attempts: %s", out)
			}
		} else if b.Tokens != nil || b.ModelUSD != nil {
			t.Errorf("missing usage must leave aggregate tokens and model cost unknown: %s", out)
		}
		if b.Accepted == nil || *b.Accepted != 0 || b.CostPerAcceptance != nil {
			t.Errorf("a pending candidate gives zero acceptances and undefined cost per acceptance: %s", out)
		}
	}
	t.Run("selected", func(t *testing.T) {
		checkPair(t, "alpha,beta", true)
	})
	t.Run("unknown-usage", func(t *testing.T) {
		// Omit usage from a successful turn of this fixture's private fake.
		path := filepath.Join(f.p.path, "codex")
		code, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		const usage = `,"usage":{"input_tokens":10,"cached_input_tokens":2,"output_tokens":4}`
		if !strings.Contains(string(code), usage) {
			t.Fatal("missing usage in the original fixture")
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(code), usage, "", 1)), 0700); err != nil {
			t.Fatal(err)
		}
		run(t, "gamma", 4, "pending")
		checkPair(t, "alpha,gamma", false)
	})

	for _, tc := range []struct{ name, ids string }{
		{"duplicate", "alpha,alpha"},
		{"unfinished", "beta,checkout"},
		{"missing", "alpha,missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.p.run(t, 3, "blocked", "benchmark", "--state-dir", f.dir, "--ids", tc.ids)
		})
	}
}
