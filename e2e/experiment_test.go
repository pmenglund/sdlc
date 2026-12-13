//go:build linux

package e2e_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExperiment(t *testing.T) {
	f := planWorkflow(t, "violation")
	f.dir = filepath.Join(t.TempDir(), "state")
	dir := gateDirectory(t)
	spec := gateInput(t, dir, "spec.json", strings.Replace(strings.Replace(pricingSpec, "128", "375", 1), `"id": "PRICE-1"`, `"id": "PRICE-1","mode":"preserve"`, 1))
	suite := filepath.Join(dir, "suite.json")
	f.p.run(t, 0, "passed", "generate", "--spec", spec, "--out", suite)
	f.expect(t, 0, "passed", "INITIALIZED", 0, "plan", "--suite", suite, "--digest", digestFile(t, suite), "--usd-per-million", "100", "--usd-per-hour", "2", "--sample-percent", "100", "--quality-floor", "100")
	f.expect(t, 1, "failed", "FAILED", 2, "run")
	run := func(code int, status, cmd, id string, extra ...string) {
		t.Helper()
		f.p.run(t, code, status, append([]string{cmd, "--state-dir", f.dir, "--id", id}, extra...)...)
	}
	run(0, "passed", "replay", "checkout", "--new-id", "trial", "--reasoning", "low", "--model", "initial", "--retry-model", "repair", "--retry-reasoning", "high")
	run(0, "passed", "run", "trial", "--step")
	run(0, "passed", "resume", "trial", "--step")
	run(0, "passed", "resume", "trial", "--step")
	writeFakeCodex(t, f.p.path, "changed")
	run(4, "pending", "resume", "trial")
	status := f.p.tool(t, binary, "status", "--id", "trial", "--state-dir", f.dir, "--format=json")
	for _, entry := range []string{`"requested_model":"initial"`, `"requested_model":"repair"`, `"reasoning":"high"`} {
		if !strings.Contains(status, entry) {
			t.Fatalf("missing %s in %s", entry, status)
		}
	}
	trace := filepath.Join(dir, "trace.json")
	run(0, "passed", "report", "trial", "--otlp", trace)
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	var traces struct {
		Resources []struct {
			Scopes []struct {
				Spans []struct {
					ID   string `json:"traceId"`
					Name string `json:"name"`
				} `json:"spans"`
			} `json:"scopeSpans"`
		} `json:"resourceSpans"`
	}
	if err := json.Unmarshal(data, &traces); err != nil || len(traces.Resources) != 1 || len(traces.Resources[0].Scopes) != 1 {
		t.Fatal("invalid OTLP envelope")
	}
	spans := traces.Resources[0].Scopes[0].Spans
	if len(spans) != 6 || len(spans[0].ID) != 32 || spans[0].Name != "sdlc.workflow" || strings.Contains(string(data), f.dir) {
		t.Fatalf("invalid spans: %s", data)
	}
	review := filepath.Join(dir, "review.json")
	compare := func(want bool, extra ...string) {
		t.Helper()
		raw := f.p.tool(t, binary, append([]string{"compare", "--state-dir", f.dir, "--id", "checkout", "--against", "trial", "--format=json"}, extra...)...)
		var report struct {
			C struct {
				Floor    int      `json:"quality_floor"`
				Met      *bool    `json:"quality_met"`
				Cost     *float64 `json:"execution_delta_usd"`
				Original struct {
					Attempts int `json:"attempts"`
					Failed   int `json:"failed_checks"`
				} `json:"reference"`
				Trial struct {
					Verified int `json:"verified"`
					Tokens   int `json:"tokens"`
					Accepted int `json:"accepted"`
				} `json:"trial"`
			} `json:"comparison"`
		}
		if err := json.Unmarshal([]byte(raw), &report); err != nil {
			t.Fatal(err)
		}
		c := report.C
		if c.Floor != 100 || c.Met == nil || *c.Met != want || c.Cost == nil || c.Original.Attempts != 2 || c.Original.Failed != 2 || c.Trial.Verified != 1 || c.Trial.Tokens != 28 || c.Trial.Accepted != 0 {
			t.Fatal(raw)
		}
	}
	compare(false)
	run(0, "passed", "audit", "trial", "--verdict", "pass", "--minutes", "8", "--out", review)
	compare(true, "--audit", review)
	run(3, "blocked", "compare", "trial", "--against", "checkout")
	f.p.git(t, "commit", "--allow-empty", "-m", "Drift")
	run(2, "error", "replay", "checkout", "--new-id", "stale")
}
