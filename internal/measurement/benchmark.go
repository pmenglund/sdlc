package measurement

import (
	"errors"
	"math"

	"github.com/pmenglund/sdlc/internal/workflow"
)

// Benchmark keeps each outcome in the denominator, including blocked tasks.
// Timing is summed across workflows, not a parallel wall-clock measurement.
type Benchmark struct {
	Tasks            int      `json:"tasks"`
	Pending          int      `json:"pending"`
	Accepted         int      `json:"accepted"`
	Failed           int      `json:"failed"`
	Blocked          int      `json:"blocked"`
	Cancelled        int      `json:"cancelled"`
	Attempts         int      `json:"attempts"`
	Retries          int      `json:"retries"`
	FailedChecks     int      `json:"failed_checks"`
	Errors           int      `json:"execution_errors"`
	Verified         int      `json:"verified"`
	Total            int      `json:"total"`
	ElapsedMS        int64    `json:"elapsed_ms"`
	BusyMS           int64    `json:"execution_ms"`
	Tokens           *int64   `json:"tokens,omitempty"`
	ModelUSD         *float64 `json:"model_usd,omitempty"`
	WorkerUSD        *float64 `json:"worker_usd,omitempty"`
	ExecutionUSD     *float64 `json:"execution_usd,omitempty"`
	AdditionalUSD    *float64 `json:"additional_usd,omitempty"`
	PerAcceptance    *float64 `json:"cost_per_acceptance_usd,omitempty"`
	AcceptanceRate   float64  `json:"acceptance_rate"`
	VerificationRate *float64 `json:"verification_rate,omitempty"`
}

func sum[T int64 | float64](a, b *T) *T {
	if a == nil || b == nil {
		return nil
	}
	return new(*a + *b)
}

// Aggregate takes local observations and, optionally, explicitly supplied
// overhead across the whole cohort. Unknown prices or usage propagate.
func Aggregate(rows []Metrics, external *float64) (*Benchmark, error) {
	if len(rows) < 1 || len(rows) > 100 {
		return nil, errors.New("select 1–100 workflows")
	}
	b := &Benchmark{Tasks: len(rows), Tokens: new(int64), ModelUSD: new(float64), WorkerUSD: new(float64), ExecutionUSD: new(float64), AdditionalUSD: external}
	seen := map[string]bool{}
	for _, m := range rows {
		if seen[m.ID] || m.ID == "" {
			return nil, errors.New("select distinct workflow IDs")
		}
		seen[m.ID] = true
		switch m.State {
		case workflow.AwaitingApproval:
			b.Accepted += m.Accepted
			b.Pending += 1 - m.Accepted
		case workflow.Blocked:
			b.Blocked++
		case workflow.Cancelled:
			b.Cancelled++
		case workflow.Failed:
			b.Failed++
		default:
			return nil, errors.New("all selected workflows must have stopped")
		}
		b.Attempts += m.Attempts
		b.Retries += m.Retries
		b.FailedChecks += m.FailedChecks
		b.Errors += m.Errors
		b.Verified += m.Verified
		b.Total += m.Total
		b.ElapsedMS += m.ElapsedMS
		b.BusyMS += m.BusyMS
		b.Tokens = sum(b.Tokens, m.Tokens)
		b.ModelUSD = sum(b.ModelUSD, m.ModelUSD)
		b.WorkerUSD = sum(b.WorkerUSD, m.WorkerUSD)
		b.ExecutionUSD = sum(b.ExecutionUSD, m.ExecutionUSD)
	}
	b.AcceptanceRate = float64(b.Accepted) / float64(b.Tasks)
	if b.Total > 0 {
		b.VerificationRate = new(float64(b.Verified) / float64(b.Total))
	}
	if external != nil {
		if *external < 0 || math.IsNaN(*external) || math.IsInf(*external, 0) {
			return nil, errors.New("invalid additional cost")
		}
		if b.ExecutionUSD != nil && b.Accepted > 0 {
			b.PerAcceptance = new((*b.ExecutionUSD + *external) / float64(b.Accepted))
		}
	}
	return b, nil
}
