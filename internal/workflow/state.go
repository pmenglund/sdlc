// Package workflow derives workflow state from an ordered journal of observations.
package workflow

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"time"

	"github.com/pmenglund/sdlc/internal/agent"
	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/worker"
)

type State string

const (
	Initialized      State = "INITIALIZED"
	Baseline         State = "BASELINE_CHECK"
	Implementing     State = "IMPLEMENTING"
	Verifying        State = "VERIFYING"
	Remediating      State = "REMEDIATING"
	Reviewing        State = "REVIEWING"
	AwaitingApproval State = "AWAITING_APPROVAL"
	Blocked          State = "BLOCKED"
	Failed           State = "FAILED"
	Cancelled        State = "CANCELLED"
)

func (s State) Stopped() bool {
	return s == AwaitingApproval || s == Blocked || s == Failed || s == Cancelled
}

type Options struct {
	WorkerImage    string        `json:"worker_image,omitempty"`
	RetryModel     string        `json:"retry_model,omitempty"`
	USDPerHour     float64       `json:"usd_per_hour,omitempty,omitzero"`
	Sample         int           `json:"sample_percent,omitempty,omitzero"`
	Quality        int           `json:"quality_floor,omitempty,omitzero"`
	Environment    string        `json:"environment,omitempty"`
	Suite          string        `json:"suite,omitempty"`
	SuiteDigest    string        `json:"suite_digest,omitempty"`
	Intent         string        `json:"intent"`
	Model          string        `json:"model,omitempty"`
	Reasoning      string        `json:"reasoning"`
	RetryReasoning string        `json:"retry_reasoning,omitempty"`
	BackendVersion string        `json:"backend_version"`
	MaxAttempts    int           `json:"max_attempts"`
	MaxEvents      int           `json:"max_history_events"`
	MaxConcurrent  int           `json:"max_concurrent"`
	Timeout        time.Duration `json:"timeout_ns"`
	AgentTimeout   time.Duration `json:"agent_timeout_ns"`
	MaxTokens      int64         `json:"max_tokens,omitempty"`
	MaxCostUSD     float64       `json:"max_cost_usd,omitempty"`
	USDPerMillion  float64       `json:"usd_per_million,omitempty"`
	MaxBytes       int64         `json:"max_workspace_bytes"`
}

func (o Options) validate() error {
	if o.WorkerImage != "" {
		if err := worker.Validate(o.WorkerImage); err != nil {
			return err
		}
	}
	if o.Sample < 0 || o.Sample > 100 || o.Quality < 0 || o.Quality > 100 || !finite(o.USDPerHour) || o.RetryModel != "" && !safeName(o.RetryModel) || o.Environment != "" && !safeName(o.Environment) {
		return errors.New("invalid experiment settings")
	}
	if (o.Suite == "") != (o.SuiteDigest == "") {
		return errors.New("provide both --suite and --digest")
	}
	if o.MaxEvents < 2 || o.MaxEvents > 64 || o.MaxConcurrent < 1 || o.MaxConcurrent > 32 {
		return errors.New("invalid limits: 2–64 history events and 1–32 concurrent workflows")
	}
	if o.MaxAttempts < 1 || o.MaxAttempts > 10 || o.Timeout <= 0 || o.Timeout > 24*time.Hour ||
		o.AgentTimeout <= 0 || o.AgentTimeout > time.Hour || o.MaxTokens < 0 ||
		o.MaxBytes < 1 || o.MaxBytes > 1<<30 {
		return errors.New("invalid limits: 1–10 attempts, up to 24h total, 1h per agent and 1 GiB per tree")
	}
	if !finite(o.MaxCostUSD) || !finite(o.USDPerMillion) || o.MaxCostUSD > 0 && o.USDPerMillion == 0 {
		return errors.New("cost cap requires a positive price per million tokens")
	}
	if !safeName(o.BackendVersion) || o.Model != "" && !safeName(o.Model) {
		return errors.New("invalid backend version or model")
	}
	efforts := []string{"low", "medium", "high", "xhigh"}
	initial := slices.Index(efforts, o.Reasoning)
	if initial < 0 {
		return errors.New("invalid reasoning effort")
	}
	if o.RetryReasoning != "" && slices.Index(efforts, o.RetryReasoning) <= initial {
		return errors.New("retry reasoning effort must exceed initial effort")
	}
	return nil
}

func finite(v float64) bool { return v >= 0 && v <= 1e9 && !math.IsNaN(v) }
func safeName(s string) bool {
	ok, _ := regexp.MatchString(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$`, s)
	return ok
}

type Plan struct {
	ReplayOf  string        `json:"replay_of,omitempty"`
	Verifier  string        `json:"verifier_digest,omitempty"`
	Platform  string        `json:"platform,omitempty"`
	ID        string        `json:"id"`
	Project   string        `json:"project"`
	Revision  string        `json:"revision"`
	Workspace string        `json:"workspace"`
	Source    string        `json:"source_digest"`
	Original  string        `json:"original_candidate_digest"`
	Created   time.Time     `json:"created_at"`
	Options   Options       `json:"options"`
	Policy    config.Config `json:"policy"`
}

type Event struct {
	Independent *proof.Run            `json:"independent,omitempty"`
	At          time.Time             `json:"at"`
	Kind        string                `json:"kind"`
	Effect      string                `json:"effect,omitempty"`
	Reason      string                `json:"reason,omitempty"`
	Digest      string                `json:"candidate_digest,omitempty"`
	Agent       *agent.Result         `json:"agent,omitempty"`
	Checks      []verification.Result `json:"checks,omitempty"`
}

type journal struct {
	Version int     `json:"version"`
	Plan    Plan    `json:"plan"`
	Events  []Event `json:"events"`
}

// Snapshot is a projection, never an input supplied by the agent or a CLI flag.
type Snapshot struct {
	Plan
	State         State    `json:"state"`
	InFlight      string   `json:"in_flight,omitempty"`
	Attempts      int      `json:"attempts"`
	Candidate     string   `json:"candidate_digest"`
	Reason        string   `json:"reason,omitempty"`
	Tokens        *int64   `json:"tokens,omitempty"`
	EstimatedCost *float64 `json:"estimated_cost_usd,omitempty"`
	Events        []Event  `json:"events"`
}

func (j journal) replay() (*Snapshot, error) {
	if j.Version != 1 || !safeName(j.Plan.ID) || j.Plan.Created.IsZero() || len(j.Events) > j.Plan.Options.MaxEvents {
		return nil, errors.New("invalid journal header")
	}
	if err := j.Plan.Options.validate(); err != nil {
		return nil, err
	}
	if err := j.Plan.Policy.Validate(); err != nil {
		return nil, err
	}
	s := &Snapshot{Plan: j.Plan, State: Initialized, Candidate: j.Plan.Original, Events: j.Events}
	for i, e := range j.Events {
		if e.At.IsZero() || s.State.Stopped() || !s.apply(e) {
			return nil, fmt.Errorf("illegal workflow event %d from %s", i+1, s.State)
		}
	}
	return s, nil
}

func (s *Snapshot) nextEffect() string {
	switch s.State {
	case Initialized:
		return "baseline"
	case Implementing:
		return fmt.Sprintf("implement-%d", s.Attempts+1)
	case Verifying:
		return fmt.Sprintf("verify-%d", s.Attempts)
	}
	return ""
}

func (s *Snapshot) spent() bool {
	return s.Tokens != nil && s.Options.MaxTokens > 0 && *s.Tokens >= s.Options.MaxTokens ||
		s.EstimatedCost != nil && s.Options.MaxCostUSD > 0 && *s.EstimatedCost >= s.Options.MaxCostUSD
}

func (s *Snapshot) apply(e Event) bool {
	if e.Independent != nil && (s.Options.Suite == "" || e.Kind != "finish" || s.State == Implementing) {
		return false
	}
	if e.Kind == "cancel" || e.Kind == "block" || e.Kind == "exhaust" {
		if e.Reason == "" || e.Agent != nil || e.Checks != nil || e.Digest != "" || e.Effect != "" {
			return false
		}
		s.State = map[string]State{"cancel": Cancelled, "block": Blocked, "exhaust": Failed}[e.Kind]
		s.Reason, s.InFlight = e.Reason, ""
		return true
	}
	if e.Reason != "" {
		return false
	}
	if e.Kind == "finish" {
		if s.InFlight == "" || e.Effect != s.InFlight {
			return false
		}
		s.InFlight = ""
		if s.State == Implementing {
			return s.agentFinished(e)
		}
		return s.checksFinished(e)
	}
	if s.InFlight != "" || e.Agent != nil || e.Checks != nil || e.Digest != "" || e.Kind != "start" && e.Effect != "" {
		return false
	}
	switch e.Kind {
	case "start":
		if e.Effect == "" || e.Effect != s.nextEffect() {
			return false
		}
		switch s.State {
		case Initialized:
			s.State = Baseline
		case Implementing:
			if s.Attempts >= s.Options.MaxAttempts || s.spent() {
				return false
			}
			s.Attempts++
		}
		s.InFlight = e.Effect
	case "retry":
		if s.State != Remediating || s.Attempts >= s.Options.MaxAttempts || s.spent() {
			return false
		}
		s.State = Implementing
	case "review":
		if s.State != Reviewing {
			return false
		}
		s.State = AwaitingApproval
	default:
		return false
	}
	return true
}

func (s *Snapshot) agentFinished(e Event) bool {
	a := e.Agent
	if a == nil || e.Checks != nil || a.Usage != nil && !a.Usage.Valid() {
		return false
	}
	o := s.Options
	if a.Usage != nil && (s.Attempts == 1 || s.Tokens != nil) {
		total := a.Usage.Input + a.Usage.Output
		if s.Tokens != nil {
			total += *s.Tokens
		}
		s.Tokens = &total
		if o.USDPerMillion > 0 {
			cost := float64(total) * o.USDPerMillion / 1e6
			s.EstimatedCost = &cost
		}
	} else {
		s.Tokens = nil
		s.EstimatedCost = nil
	}
	switch {
	case a.Failure == "cancelled":
		s.State, s.Reason = Cancelled, a.Failure
	case a.Failure == "timeout" || a.Failure == "deadline" || a.Failure == "budget":
		s.State, s.Reason = Failed, a.Failure
	case a.Failure != "":
		s.State, s.Reason = Blocked, a.Failure
	case a.Status != "implemented" || a.ExitCode == nil || *a.ExitCode != 0:
		s.State, s.Reason = Blocked, "agent"
	case s.Tokens == nil && (o.MaxTokens > 0 || o.MaxCostUSD > 0):
		s.State, s.Reason = Blocked, "usage_unavailable"
	case o.MaxTokens > 0 && *s.Tokens > o.MaxTokens || o.MaxCostUSD > 0 && *s.EstimatedCost > o.MaxCostUSD:
		s.State, s.Reason = Failed, "budget"
	case e.Digest == "" || e.Digest == s.Original:
		s.State, s.Reason = Blocked, "no_change"
	default:
		s.Candidate, s.State = e.Digest, Verifying
	}
	return true
}

func (s *Snapshot) checksFinished(e Event) bool {
	if (s.State != Baseline && s.State != Verifying) || e.Agent != nil || e.Digest != s.Candidate || len(e.Checks) != len(s.Policy.Required) {
		return false
	}
	verdict := verification.Passed
	for i, r := range e.Checks {
		if r.Name != s.Policy.Required[i] {
			return false
		}
		if verdict != verification.Passed {
			if r.Status != verification.Skipped {
				return false
			}
			continue
		}
		switch r.Status {
		case verification.Passed:
			if r.ExitCode == nil || *r.ExitCode != 0 {
				return false
			}
		case verification.Failed:
			if r.ExitCode == nil || *r.ExitCode < 0 || (*r.ExitCode == 0 && r.Name != "formatting") {
				return false
			}
		case verification.Error, verification.Cancelled:
		default:
			return false
		}
		verdict = r.Status
	}
	if verdict == verification.Passed && s.Options.Suite != "" {
		if e.Independent == nil || len(e.Independent.Results) == 0 {
			return false
		}
		for _, obs := range e.Independent.Results {
			if !obs.Passed {
				verdict = verification.Failed
			}
		}
	}
	switch {
	case verdict == verification.Cancelled:
		s.State, s.Reason = Cancelled, "cancelled"
	case verdict == verification.Error:
		s.State, s.Reason = Blocked, "verification_infrastructure"
	case s.State == Baseline && verdict != verification.Passed:
		s.State, s.Reason = Blocked, "baseline_failed"
	case s.State == Baseline:
		s.State = Implementing
	case verdict == verification.Passed:
		s.State = Reviewing
	case s.Attempts >= s.Options.MaxAttempts:
		s.State, s.Reason = Failed, "attempts_exhausted"
	default:
		s.State = Remediating
	}
	return true
}
