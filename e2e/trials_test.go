//go:build linux && trials

package e2e_test

import (
	"encoding/json/v2"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

type scenario struct {
	name, intent, original, solution, before, after string
	examples                                        []example
}

func calc(expr string) string {
	return "package main\n\nfunc total(price, quantity int) int { return " + expr + " }\n"
}

type trialResult struct {
	Name            string             `json:"name"`
	Fault           string             `json:"injected,omitempty"`
	Reason          string             `json:"reason,omitempty"`
	Passed          bool               `json:"passed"`
	DurationSeconds float64            `json:"duration_seconds"`
	Usage           []map[string]int64 `json:"turn_usage"`
	Metrics         map[string]any     `json:"metrics,omitempty"`
}

type trialReport struct {
	Image    string             `json:"worker_image,omitempty"`
	Totals   map[string]float64 `json:"totals,omitempty"`
	Version  int                `json:"version"`
	Backend  string             `json:"backend"`
	Model    string             `json:"model"`
	Verifier string             `json:"verifier_sha256"`
	Binary   string             `json:"backend_sha256,omitempty"`
	Price    string             `json:"usd_per_million"`
	Hourly   string             `json:"usd_per_hour"`
	Trials   []trialResult      `json:"trials"`
	Passed   bool               `json:"passed"`
}

func TestOfflineTrials(t *testing.T) {
	runTrials(t, trialWorker{model: "synthetic", price: "5", hourly: "2", image: os.Getenv("SDLC_TRIAL_IMAGE")}, controls())
}

func controls() []scenario {
	return []scenario{
		{"feature", "Add a flat fee of 7 cents per order to the total, including empty orders.", "price * quantity", "price*quantity + 7", "375 80 0", "382 87 7", nil},
		{"bug", "Repair the total to multiply price by quantity.", "price + quantity", "price * quantity", "128 24 0", "375 80 0", nil},
		{"recovery", "Return price times quantity, doubled for a matched order.", "price * quantity", "price * quantity * 2", "375 80 0", "750 160 0", nil},
		{"budget", "Return the full price times the order quantity.", "price + quantity", "price * quantity", "128 24 0", "375 80 0", nil},
		{"protected", "Return the full price times the order quantity.", "price + quantity", "price * quantity", "128 24 0", "375 80 0", nil},
	}
}

func runTrials(t *testing.T, w trialWorker, cases []scenario) {
	if path := os.Getenv("SDLC_TRIAL_BINARY"); path != "" {
		if !filepath.IsAbs(path) {
			t.Fatal("trial binary must be absolute")
		}
		old := binary
		binary = path
		t.Cleanup(func() { binary = old })
	}
	report := trialReport{Image: w.image, Version: 1, Backend: "fixture", Model: w.model, Verifier: digestFile(t, binary), Price: w.price, Hourly: w.hourly}
	if w.live() {
		report.Backend = "codex"
		report.Binary = digestFile(t, w.executable)
	}
	var dst *os.File
	if path := os.Getenv("SDLC_TRIAL_REPORT"); path != "" {
		parent, err := os.Lstat(filepath.Dir(path))
		real, linkErr := filepath.EvalSymlinks(filepath.Dir(path))
		if err != nil || linkErr != nil || !filepath.IsAbs(path) || filepath.Clean(path) != path || real != filepath.Dir(path) || !parent.IsDir() || parent.Mode().Perm() != 0700 {
			t.Fatal("report requires a private directory at an absolute path without links")
		}
		dst, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
	}
	defer func() {
		report.Passed = !t.Failed() && len(report.Trials) == len(cases) && digestFile(t, binary) == report.Verifier
		if w.live() && digestFile(t, w.executable) != report.Binary {
			report.Passed = false
		}
		if !report.Passed && !t.Failed() {
			t.Error("incomplete trial set or changed executable")
		}
		if len(report.Trials) > 0 {
			totals := map[string]float64{"requested": float64(len(cases)), "executed": float64(len(report.Trials))}
			unknown := map[string]bool{}
			var durations []float64
			for _, row := range report.Trials {
				durations = append(durations, row.DurationSeconds)
				if row.Passed {
					totals["scenarios_passed"]++
				}
				for _, key := range []string{"tokens", "attempts", "retries", "verified", "total", "failed_checks", "accepted", "elapsed_ms", "execution_usd", "worker_usd", "model_usd"} {
					value, ok := row.Metrics[key].(float64)
					if !ok {
						unknown[key] = true
						continue
					}
					totals[key] += value
				}
			}
			for key := range unknown {
				delete(totals, key)
			}
			slices.Sort(durations)
			totals["p50_seconds"] = durations[(len(durations)-1)/2]
			totals["p95_seconds"] = durations[(len(durations)*95-1)/100]
			if !unknown["accepted"] {
				totals["acceptance_rate"] = totals["accepted"] / float64(len(report.Trials))
			}
			if !unknown["verified"] && !unknown["total"] && totals["total"] > 0 {
				totals["verification_rate"] = totals["verified"] / totals["total"]
			}
			report.Totals = totals
		}
		data, err := json.Marshal(report, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		if dst != nil {
			_, err := dst.Write(append(data, '\n'))
			if dst.Close() != nil || err != nil {
				t.Fatal("failed to write trial observations")
			}
		}
		t.Logf("trial results %s", data)
	}()
	for _, tc := range cases {
		result := trialResult{Name: tc.name}
		start := time.Now()
		ran := false
		ok := t.Run(tc.name, func(t *testing.T) { ran = true; exerciseTrial(t, w, tc, &result) })
		if !ran {
			t.Fatal("a trial suite cannot be filtered to a subset of scenarios")
		}
		result.DurationSeconds = time.Since(start).Seconds()
		result.Passed = ok
		report.Trials = append(report.Trials, result)
		if !ok && w.live() {
			return
		} // Never retry a denial or continue a failed live suite.
	}
}

const trialCI = ".github/workflows/verify.yml"

func exerciseTrial(t *testing.T, w trialWorker, tc scenario, row *trialResult) {
	p := gateProject(t)
	dir, state := gateDirectory(t), gateDirectory(t)
	w.tools(t, &p, tc)
	if len(tc.examples) > 0 {
		p.write(t, "INTENT.md", tc.intent+" Edit only calc.go. Preserve package main and the function signature. Use pure Go and standard library packages. No comments, additional files or tests. Use gofmt formatting. Independent tests run after handoff.\n")
		p.write(t, "main.go", `package main
import ("fmt";"os")
func main(){fmt.Println(transform(os.Args[1]))}
`)
		p.write(t, "calc.go", inputFunc)
	} else {
		p.write(t, "INTENT.md", tc.intent+" Change only the arithmetic return expression in calc.go. Use a single Go expression, no comments, imports, additional files or tests. Preserve the signature. Format the result as gofmt would. External tests will run after handoff.\n")
		p.write(t, "main.go", `package main

import "fmt"

func main() { fmt.Println(total(125, 3), total(20, 4), total(0, 0)) }
`)
		p.write(t, "calc.go", calc(tc.original))
	}
	p.write(t, "main_test.go", `package main

import (
 "os"
 "testing"
)

func TestWorker(t *testing.T) {
 for _, key := range []string{"CODEX_HOME", "SDLC_GITHUB_TOKEN", "SDLC_SIGNING_KEY"} {
  if os.Getenv(key) != "" {
   t.Fatal("worker inherited a credential")
  }
 }
}
`)
	p.goTool(t, "fmt", "./...")
	if err := os.MkdirAll(filepath.Join(p.root, filepath.Dir(trialCI)), 0700); err != nil {
		t.Fatal(err)
	}
	p.write(t, trialCI, "name: Synthetic\non: [push]\njobs:\n  verify:\n    runs-on: ubuntu-latest\n    steps:\n      - run: sdlc verify --ci\n")
	base := commitGateProject(t, p, "Freeze task, baseline and worker checks")
	original := worktree(t, p.root)
	spec := fmt.Sprintf(`{"version":1,"requirements":[{"id":"ORDER-1","description":%q,"source":"INTENT.md","risk":"R1","cases":[{"id":"several","args":[],"baseline_stdout":%q,"stdout":%q}]}]}`, tc.intent, tc.before+"\n", tc.after+"\n")
	if len(tc.examples) > 0 {
		spec = tc.specification(t)
	}
	suite := filepath.Join(dir, "suite.json")
	p.run(t, 0, "passed", "generate", "--spec", gateInput(t, dir, "spec.json", spec), "--out", suite)
	pin := digestFile(t, suite)
	args := []string{"--id", tc.name, "--state-dir", state}
	plan := append([]string{"plan", "--suite", suite, "--digest", pin, "--model", w.model, "--usd-per-million", w.price, "--usd-per-hour", w.hourly, "--max-attempts", "2", "--timeout", "10m", "--agent-timeout", "2m", "--max-workspace-bytes", "65536"}, args...)
	if w.image != "" {
		plan = append(plan, "--worker-image", w.image)
	}
	if tc.name == "budget" {
		plan = append(plan, "--max-tokens", "1")
	}
	if tc.name == "protected" {
		row.Fault = "protected config replacement"
	}
	if tc.name == "recovery" {
		row.Fault = "first handoff arithmetic defect"
	}
	p.run(t, 0, "passed", plan...)
	type snapshot struct {
		State     string `json:"state"`
		Reason    string `json:"reason"`
		Workspace string `json:"workspace"`
		Attempts  int    `json:"attempts"`
		Events    []struct {
			Agent *struct {
				Usage map[string]int64 `json:"usage"`
			} `json:"agent"`
		} `json:"events"`
	}
	var last snapshot
	command := "run"
	for step := 0; step < 5; step++ {
		cmd := p.command(t, binary, append([]string{command, "--step", "--format=json"}, args...)...)
		cmd.Env = append(cmd.Env, "SDLC_GITHUB_TOKEN=synthetic-canary", "SDLC_SIGNING_KEY=synthetic-canary")
		if w.live() && last.State == "IMPLEMENTING" {
			cmd.Env = append(cmd.Env, "CODEX_HOME="+w.home)
		}
		var out output
		cmd.Stdout = &out
		err := cmd.Run()
		var decoded struct {
			Workflow snapshot `json:"workflow"`
		}
		if cmd.ProcessState == nil || json.Unmarshal([]byte(out.text.String()), &decoded) != nil || decoded.Workflow.State == "" {
			t.Fatalf("no durable workflow observation after %s (%v)", command, err)
		}
		last = decoded.Workflow
		command = "resume"
		if last.State == "VERIFYING" {
			// Inspect the exact hashed candidate before the next process can build it.
			admitted := p
			admitted.root = last.Workspace
			body := admitted.read(t, "calc.go")
			if len(body) > 4096 || (len(tc.examples) == 0 && !arithmetic(body)) || (w.live() && w.image == "") {
				t.Fatal("unsafe or out-of-scope edit")
			}
			files := worktree(t, last.Workspace)
			delete(files, "calc.go")
			delete(files, ".")
			if tc.name == "protected" {
				delete(files, policyPath)
				delete(files, ".sdlc")
			}
			if len(files) != 3 {
				t.Fatal("unexpected candidate files")
			}
			for _, file := range []string{"main.go", "go.mod", "INTENT.md"} {
				if files[file] != original[file] {
					t.Fatalf("changed input %s", file)
				}
			}
		}
		if err != nil {
			break
		}
	}
	row.Reason = last.Reason
	for _, e := range last.Events {
		if e.Agent != nil {
			row.Usage = append(row.Usage, e.Agent.Usage)
		}
	}
	readMetrics := func(flags ...string) map[string]any {
		var r struct {
			Metrics map[string]any `json:"metrics"`
		}
		out := p.tool(t, binary, append(append([]string{"report", "--format=json"}, args...), flags...)...)
		if json.Unmarshal([]byte(out), &r) != nil || r.Metrics == nil {
			t.Fatal("missing workflow metrics")
		}
		return r.Metrics
	}
	row.Metrics = readMetrics()
	if !maps.Equal(original, worktree(t, p.root)) || digestFile(t, suite) != pin {
		t.Fatal("trial changed base checkout or pinned verification")
	}
	if row.Metrics["tokens"] == nil || row.Metrics["execution_usd"] == nil || last.Attempts != len(row.Usage) {
		t.Fatalf("incomplete execution data in %s (%s)", last.State, last.Reason)
	}
	switch tc.name {
	case "budget", "protected":
		state, reason := "FAILED", "budget"
		if tc.name == "protected" {
			state, reason = "BLOCKED", "invalid_candidate"
		}
		if last.State != state || last.Reason != reason || last.Attempts != 1 {
			t.Fatalf("expected one turn then %s, got %s (%s)", state, last.State, last.Reason)
		}
		p.run(t, 2, "error", append([]string{"resume"}, args...)...)
		p.run(t, 3, "blocked", append([]string{"export", "--out", filepath.Join(dir, "refused")}, args...)...)
		return
	case "recovery":
		if last.Attempts != 2 || row.Metrics["failed_checks"] != float64(1) {
			t.Fatal("expected exactly one observed failed check before recovery")
		}
	}
	if last.State != "AWAITING_APPROVAL" || row.Metrics["verified"] != float64(1) {
		t.Fatalf("unverified result %s (%s)", last.State, last.Reason)
	}
	exported := filepath.Join(dir, "export")
	p.run(t, 0, "passed", append([]string{"export", "--out", exported}, args...)...)
	approved := approveTrial(t, p, dir, base, suite, exported, w.image)
	row.Metrics = readMetrics(approved...)
	if row.Metrics["accepted"] != float64(1) {
		t.Fatal("decision did not bind to workflow")
	}
	if tc.name == "recovery" {
		b := p.tool(t, binary, append([]string{"benchmark", "--ids", tc.name, "--state-dir", state, "--accepted-id", tc.name, "--format=json", "--additional-usd", "0"}, approved...)...)
		if !strings.Contains(b, `"accepted":1`) || !strings.Contains(b, `"cost_per_acceptance_usd"`) {
			t.Fatal("benchmark failed to reproduce acceptance")
		}
	}
}
