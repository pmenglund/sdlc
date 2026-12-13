package workflow

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pmenglund/sdlc/internal/agent"
	"github.com/pmenglund/sdlc/internal/verification"
)

func TestUsageBudgets(t *testing.T) {
	usage := &agent.Usage{Input: 8, Output: 2, Cached: new(int64(3))}
	for _, tc := range []struct {
		maxTokens int64
		maxCost   float64
		usage     *agent.Usage
		want      State
		reason    string
	}{
		{0, 0, nil, Verifying, ""},
		{1, 0, nil, Blocked, "usage_unavailable"},
		{0, 1, nil, Blocked, "usage_unavailable"},
		{9, 0, usage, Failed, "budget"},
		{0, 0.009, usage, Failed, "budget"},
		{10, 0.01, usage, Verifying, ""},
	} {
		s := Snapshot{Plan: testPlan(), State: Implementing, InFlight: "implement-1", Attempts: 1}
		s.Options.MaxTokens, s.Options.MaxCostUSD, s.Options.USDPerMillion = tc.maxTokens, tc.maxCost, 1000
		result := &agent.Result{Status: "implemented", ExitCode: new(0), Usage: tc.usage}
		if !s.apply(Event{Kind: "finish", Effect: s.InFlight, Agent: result, Digest: "new"}) || s.State != tc.want || s.Reason != tc.reason {
			t.Fatalf("case %+v: %+v", tc, s)
		}
		if tc.usage == nil && (s.Tokens != nil || s.EstimatedCost != nil) {
			t.Fatal("invented usage")
		}
		if tc.usage != nil && (*s.Tokens != 10 || *s.EstimatedCost != .01) {
			t.Fatal("wrong totals")
		}
	}
}

func TestLimits(t *testing.T) {
	for _, mutate := range []func(*Options){
		func(o *Options) { o.MaxAttempts = 11 },
		func(o *Options) { o.MaxConcurrent = 0 },
		func(o *Options) { o.MaxEvents = 65 },
		func(o *Options) { o.MaxTokens = -1 },
		func(o *Options) { o.AgentTimeout = 2 * time.Hour },
		func(o *Options) { o.MaxBytes = 0 },
		func(o *Options) { o.MaxCostUSD = 1 },
		func(o *Options) { o.USDPerMillion = math.NaN() },
		func(o *Options) { o.Reasoning = "random" },
		func(o *Options) { o.RetryReasoning = "low" },
		func(o *Options) { o.Model = "--unexpected" },
	} {
		o := testPlan().Options
		mutate(&o)
		if err := o.validate(); err == nil {
			t.Fatalf("allowed %+v", o)
		}
	}
}

func TestConcurrentLimit(t *testing.T) {
	s := store{dir: filepath.Join(t.TempDir(), "id")}
	if err := s.capacity(2, true); err != nil {
		t.Fatal(err)
	}
	if err := s.capacity(3, true); err == nil {
		t.Fatal("mismatched limit")
	}
	first, err := s.slot(2)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.slot(2)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if _, err := s.slot(2); err == nil {
		t.Fatal("exceeded concurrent limit")
	}
	first.Close()
	next, err := s.slot(2)
	if err != nil {
		t.Fatal(err)
	}
	next.Close()
}

type waitingAgent struct{ request agent.Request }

func (a *waitingAgent) Execute(ctx context.Context, req agent.Request) (agent.Result, error) {
	a.request = req
	<-ctx.Done()
	return agent.Result{}, ctx.Err()
}

func TestAgentDeadline(t *testing.T) {
	a := &waitingAgent{}
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "intent.md"), []byte("task"), 0600); err != nil {
		t.Fatal(err)
	}
	s := Snapshot{Plan: testPlan(), State: Implementing, InFlight: "implement-2", Attempts: 2, Tokens: new(int64(40))}
	s.Options.MaxTokens, s.Options.AgentTimeout = 50, time.Millisecond
	s.Options.RetryReasoning = "high"
	s.Events = []Event{{Checks: []verification.Result{{Name: "unit", Status: verification.Failed, Detail: "go exited 1", Diagnostic: "untrusted"}}}}
	event := (Engine{Agent: a}).implement(t.Context(), base, &s)
	if !s.apply(event) || s.State != Failed || s.Reason != "timeout" {
		t.Fatalf("%+v", s)
	}
	if a.request.RemainingTokens != 10 || a.request.Feedback != "unit: go exited 1" || a.request.EffectID != "implement-2" || a.request.Reasoning != "high" {
		t.Fatalf("%+v", a.request)
	}
}
