package measurement

import (
	"math"
	"testing"
	"time"

	"github.com/pmenglund/sdlc/internal/workflow"
)

func TestCohort(t *testing.T) {
	rows := []Metrics{
		{ID: "ready", State: workflow.AwaitingApproval, Verified: 1, Total: 1, Accepted: 1, ExecutionUSD: new(1.5)},
		{ID: "blocked", State: workflow.Blocked, Total: 1, ExecutionUSD: new(0.5)},
		{ID: "cancelled", State: workflow.Cancelled, ExecutionUSD: new(1.0)},
	}
	b, err := Aggregate(rows, new(1.0))
	if err != nil || b.Pending != 0 || b.Accepted != 1 || b.Cancelled != 1 || b.Blocked != 1 || b.AcceptanceRate != 1.0/3 || *b.VerificationRate != .5 || *b.PerAcceptance != 4 || b.ModelUSD != nil {
		t.Fatalf("%+v %v", b, err)
	}
	for _, usd := range []float64{-1, math.Inf(1), math.NaN()} {
		if _, err := Aggregate(rows, &usd); err == nil {
			t.Fatal("invalid cost")
		}
	}
	for _, bad := range [][]Metrics{nil, make([]Metrics, 101), {rows[0], rows[0]}, {{ID: "unfinished", State: workflow.Implementing}}} {
		if _, err := Aggregate(bad, nil); err == nil {
			t.Fatal("invalid cohort")
		}
	}
}

func TestRejectedVerificationPreservesTurn(t *testing.T) {
	start := time.Now()
	w := &workflow.Snapshot{State: workflow.Blocked, Attempts: 1, Tokens: new(int64(14)), EstimatedCost: new(0.5), Events: []workflow.Event{
		{Kind: "start", Effect: "verify-1", At: start},
		{Kind: "block", Reason: "invalid_candidate", At: start.Add(time.Second)},
	}}
	w.Options.USDPerHour = 1
	m := Summarize(w)
	if m.Tokens == nil || *m.Tokens != 14 || m.ExecutionUSD == nil || m.BusyMS != 1000 || m.Accepted != 0 || m.Errors != 1 {
		t.Fatal(m)
	}
}
