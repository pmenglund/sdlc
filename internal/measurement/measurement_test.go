package measurement

import (
	"math"
	"testing"
	"time"

	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/workflow"
)

func TestCostAndAcceptance(t *testing.T) {
	start := time.Unix(1000, 0)
	r := proof.Run{Source: "candidate", Program: "wasm", Passed: 1, Results: []proof.Observation{{Requirement: "A", Passed: true}}}
	w := workflow.Snapshot{Plan: workflow.Plan{Source: "source", Revision: "original", Verifier: "verifier", Options: workflow.Options{SuiteDigest: "suite", USDPerHour: 36}, Created: start}, State: workflow.AwaitingApproval, Attempts: 1, Tokens: new(int64(7)), EstimatedCost: new(1.5), Candidate: "editable", Events: []workflow.Event{
		{Kind: "start", Effect: "baseline", At: start},
		{Kind: "finish", Effect: "baseline", At: start.Add(time.Second), Independent: &r},
		{Kind: "start", Effect: "verify-1", At: start.Add(3 * time.Second)},
		{Kind: "finish", Effect: "verify-1", At: start.Add(4 * time.Second), Independent: &r, Digest: "editable"},
	}}
	m := Summarize(&w)
	if m.Accepted != 0 || m.PerAcceptance != nil || *m.WorkerUSD != 0.02 || m.ElapsedMS != 4000 || m.BusyMS != 2000 || *m.TokensPerVerified != 7 {
		t.Fatal(m)
	}
	proofResult := proof.Evidence{Base: "original", SuiteDigest: "suite", Verifier: "verifier", Baseline: proof.Run{Source: "source"}, Candidate: r, Total: 1, Verified: 1}
	wrong := proofResult
	wrong.Candidate.Source = "other"
	if m.Bind(&w, &wrong) == nil || m.Accepted != 0 {
		t.Fatal("mismatched evidence linked")
	}
	if err := m.Bind(&w, &proofResult); err != nil || m.Accepted != 1 || m.PerAcceptance != nil {
		t.Fatalf("bad acceptance %v", err)
	}
	if err := m.IncludeExternal(2); err != nil || *m.PerAcceptance != 3.52 {
		t.Fatal("missing external costs")
	}
	if m.IncludeExternal(math.NaN()) == nil {
		t.Fatal("invalid overhead")
	}
}

func TestIncompleteUsage(t *testing.T) {
	w := &workflow.Snapshot{State: workflow.Blocked, Attempts: 2, Tokens: new(int64(50)), EstimatedCost: new(0.1), Events: []workflow.Event{{Kind: "start", Effect: "implement-2", At: time.Now()}, {Kind: "block", Reason: "unknown_effect_outcome", At: time.Now()}}}
	m := Summarize(w)
	if m.Tokens != nil || m.ModelUSD != nil || m.Errors != 1 || m.Retries != 1 {
		t.Fatal(m)
	}
}
