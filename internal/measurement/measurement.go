// Package measurement projects local workflow observations. It never grants
// approval or automatically promotes an experimental strategy.
package measurement

import (
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/workflow"
)

type Metrics struct {
	ID                string         `json:"id"`
	State             workflow.State `json:"state"`
	ReplayOf          string         `json:"replay_of,omitempty"`
	Attempts          int            `json:"attempts"`
	Retries           int            `json:"retries"`
	Accepted          int            `json:"accepted"`
	Tokens            *int64         `json:"tokens,omitempty"`
	ModelUSD          *float64       `json:"model_usd,omitempty"`
	WorkerUSD         *float64       `json:"worker_usd,omitempty"`
	ExecutionUSD      *float64       `json:"execution_usd,omitempty"`
	AdditionalUSD     *float64       `json:"additional_usd,omitempty"`
	PerAcceptance     *float64       `json:"cost_per_acceptance_usd,omitempty"`
	TokensPerVerified *float64       `json:"tokens_per_verified_requirement,omitempty"`
	ElapsedMS         int64          `json:"elapsed_ms"`
	BusyMS            int64          `json:"execution_ms"`
	AgentMS           int64          `json:"agent_ms"`
	ChecksMS          int64          `json:"checks_ms"`
	FailedChecks      int            `json:"failed_checks"`
	Errors            int            `json:"execution_errors"`
	Verified          int            `json:"verified"`
	Total             int            `json:"total"`
	Sampled           bool           `json:"sampled"`
}

func Summarize(w *workflow.Snapshot) Metrics {
	m := Metrics{ID: w.ID, State: w.State, ReplayOf: w.ReplayOf, Attempts: w.Attempts, Retries: max(0, w.Attempts-1), Tokens: w.Tokens, ModelUSD: w.EstimatedCost}
	// A stable sample is shared by matched trials, regardless of their outcomes.
	h := sha256.Sum256([]byte(w.Source + "\n" + w.Options.Intent + "\n" + w.Options.SuiteDigest))
	m.Sampled = int(binary.BigEndian.Uint32(h[:4])%100) < w.Options.Sample
	var start time.Time
	var effect string
	var busy time.Duration
	incomplete := false
	for _, e := range w.Events {
		m.ElapsedMS = max(m.ElapsedMS, e.At.Sub(w.Created).Milliseconds())
		switch e.Kind {
		case "start":
			start = e.At
			effect = e.Effect
			if e.Effect != "baseline" {
				m.Verified = 0
			}
		case "finish":
			if !start.IsZero() && e.At.After(start) {
				busy += e.At.Sub(start)
			}
			start = time.Time{}
		case "block", "cancel", "exhaust":
			// Rejected verification inputs end an observed local operation.
			// They do not erase the usage of a completed implementation.
			if !start.IsZero() && strings.HasPrefix(effect, "verify-") && e.Reason != "unknown_effect_outcome" {
				if e.At.After(start) {
					busy += e.At.Sub(start)
				}
				start = time.Time{}
				m.Errors++
			}
			incomplete = !start.IsZero()
		}
		if e.Agent != nil {
			m.AgentMS += e.Agent.DurationMS
			if e.Agent.Failure != "" {
				m.Errors++
			}
		}
		for _, check := range e.Checks {
			m.ChecksMS += check.DurationMS
			if check.Status == verification.Failed {
				m.FailedChecks++
			}
			if check.Status == verification.Error {
				m.Errors++
			}
		}
		if e.Independent != nil {
			if e.Effect == "baseline" {
				seen := map[string]bool{}
				for _, obs := range e.Independent.Results {
					seen[obs.Requirement] = true
				}
				m.Total = len(seen)
				if e.Independent.Passed < m.Total {
					m.FailedChecks++
				}
			} else {
				m.Verified = e.Independent.Passed
				if m.Verified < m.Total {
					m.FailedChecks++
				}
			}
		}
	}
	if incomplete || !start.IsZero() {
		m.Tokens = nil
		m.ModelUSD = nil
		m.Errors++
	}
	m.BusyMS = busy.Milliseconds()
	if m.Verified > 0 && m.Tokens != nil {
		m.TokensPerVerified = new(float64(*m.Tokens) / float64(m.Verified))
	}
	if w.Options.USDPerHour > 0 && !incomplete && start.IsZero() {
		m.WorkerUSD = new(busy.Hours() * w.Options.USDPerHour)
		if m.ModelUSD != nil {
			m.ExecutionUSD = new(*m.ModelUSD + *m.WorkerUSD)
		}
	}
	return m
}

// Bind accepts only a successfully reproduced governance decision for the
// identical assembled candidate and independent suite. Reports remain local.
func (m *Metrics) Bind(w *workflow.Snapshot, ev *proof.Evidence) error {
	if ev == nil || w.State != workflow.AwaitingApproval || ev.Base != w.Revision || ev.Baseline.Source != w.Source || w.Verifier != ev.Verifier || w.Options.SuiteDigest != ev.SuiteDigest || ev.Total == 0 || ev.Verified != ev.Total {
		return errors.New("acceptance is unrelated to this workflow")
	}
	for _, e := range slices.Backward(w.Events) {
		if e.Independent != nil {
			if e.Digest != w.Candidate || e.Independent.Source != ev.Candidate.Source || e.Independent.Program != ev.Candidate.Program {
				return errors.New("accepted tree differs from workflow candidate")
			}
			m.Accepted = 1
			return nil
		}
	}
	return errors.New("no verified candidate")
}

// IncludeExternal accounts for review and CI costs outside the journal.
// Missing costs remain unknown instead of implicitly contributing zero.
func (m *Metrics) IncludeExternal(usd float64) error {
	if usd < 0 || math.IsNaN(usd) || math.IsInf(usd, 0) {
		return errors.New("additional cost must be finite and nonnegative")
	}
	m.AdditionalUSD = &usd
	if m.ExecutionUSD != nil && m.Accepted > 0 {
		m.PerAcceptance = new((*m.ExecutionUSD + usd) / float64(m.Accepted))
	}
	return nil
}

type Audit struct {
	Source    string `json:"source"`
	Candidate string `json:"candidate"`
	Workflow  string `json:"workflow"`
	Verdict   string `json:"verdict"`
	Minutes   int    `json:"minutes"`
	Agrees    bool   `json:"agrees"`
}

func Review(w *workflow.Snapshot, verdict string, minutes int) (Audit, error) {
	if !Summarize(w).Sampled || !w.State.Stopped() || minutes < 1 || minutes > 1440 || verdict != "pass" && verdict != "fail" {
		return Audit{}, errors.New("expected a sampled completed workflow, pass or fail, and 1–1440 review minutes")
	}
	return Audit{w.Source, w.Candidate, w.ID, verdict, minutes, (verdict == "pass") == (w.State == workflow.AwaitingApproval)}, nil
}

type Comparison struct {
	Reference    Metrics  `json:"reference"`
	Trial        Metrics  `json:"trial"`
	QualityFloor int      `json:"quality_floor"`
	QualityMet   bool     `json:"quality_met"`
	DeltaUSD     *float64 `json:"execution_delta_usd,omitempty"`
	DeltaTokens  *int64   `json:"token_delta,omitempty"`
	Review       *Audit   `json:"review,omitempty"`
}

func Compare(a, b *workflow.Snapshot, audit string) (*Comparison, error) {
	if !a.State.Stopped() || !b.State.Stopped() || b.ReplayOf != a.ID || a.ID == b.ID || a.Revision != b.Revision || a.Source != b.Source || a.Verifier == "" || a.Verifier != b.Verifier || a.Platform != b.Platform {
		return nil, errors.New("expected a completed matched replay")
	}
	left, right := a.Options, b.Options
	// Only model routing, effort and the operator price may differ.
	left.Model, left.RetryModel, left.Reasoning, left.RetryReasoning, left.USDPerMillion = right.Model, right.RetryModel, right.Reasoning, right.RetryReasoning, right.USDPerMillion
	if left != right {
		return nil, errors.New("different task, limits or verification inputs")
	}
	x, y := Summarize(a), Summarize(b)
	c := &Comparison{Reference: x, Trial: y, QualityFloor: max(1, a.Options.Quality)}
	if x.Tokens != nil && y.Tokens != nil {
		c.DeltaTokens = new(*y.Tokens - *x.Tokens)
	}
	if x.ExecutionUSD != nil && y.ExecutionUSD != nil {
		c.DeltaUSD = new(*y.ExecutionUSD - *x.ExecutionUSD)
	}
	if audit != "" {
		var supplied Audit
		if _, err := artifact.Load(audit, &supplied); err != nil {
			return nil, err
		}
		expected, err := Review(b, supplied.Verdict, supplied.Minutes)
		if err != nil || expected != supplied {
			return nil, errors.New("review does not match trial")
		}
		c.Review = &supplied
	}
	c.QualityMet = y.State == workflow.AwaitingApproval && x.Total > 0 && x.Total == y.Total && y.Verified >= x.Verified && 100*y.Verified >= y.Total*c.QualityFloor && (!y.Sampled || c.Review != nil && c.Review.Agrees)
	return c, nil
}
