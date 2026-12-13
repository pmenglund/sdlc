package workflow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/pmenglund/sdlc/internal/agent"
	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/worker"
	"github.com/pmenglund/sdlc/internal/workspace"
)

// Engine is scoped to one invocation. State lives outside the candidate.
type Engine struct {
	Root, Project string
	Agent         agent.Agent
}

func (e Engine) Create(ctx context.Context, id string, opts Options) (*Snapshot, error) {
	return e.create(ctx, id, opts, nil)
}

type Strategy struct {
	Model, RetryModel, Reasoning, RetryReasoning string
	Price                                        float64
}

// Replay stages a fresh experiment and never changes or resumes the original.
func (e Engine) Replay(ctx context.Context, previous, id string, strategy Strategy) (*Snapshot, error) {
	w, err := e.Status(previous)
	if err != nil {
		return nil, err
	}
	if !w.State.Stopped() || w.Verifier == "" {
		return nil, errors.New("replay needs a completed run with pinned tooling")
	}
	opts := w.Options
	if strategy.Model != "" {
		opts.Model = strategy.Model
	}
	if strategy.Reasoning != "" {
		opts.Reasoning = strategy.Reasoning
	}
	opts.RetryModel = strategy.RetryModel
	opts.RetryReasoning = strategy.RetryReasoning
	if strategy.Price != -1 && !finite(strategy.Price) {
		return nil, errors.New("invalid experiment price")
	}
	if strategy.Price >= 0 {
		opts.USDPerMillion = strategy.Price
	}
	return e.create(ctx, id, opts, &w.Plan)
}

func (e Engine) create(ctx context.Context, id string, opts Options, prior *Plan) (*Snapshot, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if opts.Suite != "" {
		if _, err := proof.Load(opts.Suite, opts.SuiteDigest); err != nil {
			return nil, err
		}
	}
	revision, err := workspace.Revision(ctx, e.Project)
	if err != nil {
		return nil, err
	}
	s, err := openStore(e.Root, id, e.Project, true)
	if err != nil {
		return nil, err
	}
	defer s.handle.Close()
	if err := s.lock(); err != nil {
		return nil, err
	}
	// Only clean up an exclusively created directory with no published plan.
	defer func() {
		if _, err := os.Lstat(filepath.Join(s.dir, "journal.json")); os.IsNotExist(err) {
			_ = os.RemoveAll(s.dir)
		}
	}()
	base := filepath.Join(s.dir, "source")
	if err := workspace.Snapshot(ctx, e.Project, revision, base, opts.MaxBytes); err != nil {
		return nil, err
	}
	if _, err := workspace.Intent(base, opts.Intent); err != nil {
		return nil, err
	}
	policy, err := config.Load(base)
	if err != nil {
		return nil, err
	}
	source, err := workspace.Digest(ctx, base, opts.MaxBytes)
	if err != nil {
		return nil, err
	}
	candidate := filepath.Join(s.dir, "candidate")
	digest, err := workspace.Candidate(ctx, base, candidate, opts.MaxBytes)
	if err != nil {
		return nil, err
	}
	verifier, err := proof.VerifierDigest()
	if err != nil {
		return nil, err
	}
	platform := runtime.GOOS + "/" + runtime.GOARCH + "/" + runtime.Version()
	replayOf := ""
	if prior != nil {
		if prior.Verifier != verifier || prior.Source != source || prior.Revision != revision || prior.Original != digest || prior.Platform != platform {
			return nil, errors.New("replay inputs or execution environment changed")
		}
		replayOf = prior.ID
	}
	if err := s.capacity(opts.MaxConcurrent, true); err != nil {
		return nil, err
	}
	s.data = journal{Version: 1, Events: []Event{}, Plan: Plan{Verifier: verifier, Platform: platform, ReplayOf: replayOf, ID: id, Project: e.Project, Revision: revision, Workspace: candidate,
		Source: source, Original: digest, Options: opts, Policy: policy, Created: time.Now().UTC()}}
	return s.save()
}

func (e Engine) Status(id string) (*Snapshot, error) {
	s, err := openStore(e.Root, id, e.Project, false)
	if err != nil {
		return nil, err
	}
	defer s.handle.Close()
	return s.load(e.Project)
}

func (s *store) cancelled() bool {
	_, err := os.Lstat(filepath.Join(s.dir, "cancel"))
	return !os.IsNotExist(err)
}

func (e Engine) Cancel(ctx context.Context, id string) (*Snapshot, error) {
	s, err := openStore(e.Root, id, e.Project, false)
	if err != nil {
		return nil, err
	}
	defer s.handle.Close()
	view, err := s.load(e.Project)
	if err != nil {
		return nil, err
	}
	if view.State.Stopped() {
		return nil, errors.New("workflow already stopped")
	}
	// A running writer will see this request and cancel its child context.
	f, err := os.OpenFile(filepath.Join(s.dir, "cancel"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		if err := errors.Join(f.Close(), s.handle.Sync()); err != nil {
			return nil, err
		}
	} else if !os.IsExist(err) {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for {
		err = s.lock()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, errors.New("cancellation requested, check status")
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err != nil {
		return nil, err
	}
	view, err = s.load(e.Project)
	if err != nil {
		return nil, err
	}
	if view.State == Cancelled {
		return view, nil
	}
	if view.State.Stopped() {
		return nil, errors.New("workflow already stopped")
	}
	return s.record(Event{Kind: "cancel", Reason: "operator"})
}

func (s *store) watch(ctx context.Context, cancel context.CancelFunc) {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.cancelled() {
				cancel()
				return
			}
		}
	}
}

func halt(reason string) Event { return Event{Kind: "block", Reason: reason} }

func interrupted(ctx context.Context) Event {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return Event{Kind: "exhaust", Reason: "deadline"}
	}
	return Event{Kind: "cancel", Reason: "cancelled"}
}

func (e Engine) Run(ctx context.Context, id string, resume, step bool) (*Snapshot, error) {
	s, err := openStore(e.Root, id, e.Project, false)
	if err != nil {
		return nil, err
	}
	defer s.handle.Close()
	if err := s.lock(); err != nil {
		return nil, fmt.Errorf("cannot acquire workflow lock: %w", err)
	}
	w, err := s.load(e.Project)
	if err != nil {
		return nil, err
	}
	if w.State.Stopped() || resume == (w.State == Initialized) {
		return nil, fmt.Errorf("invalid operation in %s", w.State)
	}
	if w.Verifier != "" {
		if digest, err := proof.VerifierDigest(); err != nil || digest != w.Verifier {
			return s.record(halt("verifier_changed"))
		}
	}
	if w.InFlight != "" {
		return s.record(halt("unknown_effect_outcome"))
	}
	slot, err := s.slot(w.Options.MaxConcurrent)
	if err != nil {
		return nil, err
	}
	defer slot.Close()
	ctx, cancel := context.WithDeadline(ctx, w.Created.Add(w.Options.Timeout))
	defer cancel()
	go s.watch(ctx, cancel)
	base := filepath.Join(s.dir, "source")
	completed := false
	for !w.State.Stopped() {
		if ctx.Err() != nil || s.cancelled() {
			return s.record(interrupted(ctx))
		}
		if err := guard(ctx, base, w); err != nil {
			if ctx.Err() != nil {
				return s.record(interrupted(ctx))
			}
			return s.record(failure(err, "snapshot_changed"))
		}
		switch w.State {
		case Reviewing:
			return s.record(Event{Kind: "review"})
		case Remediating:
			if len(w.Events)+2 > w.Options.MaxEvents {
				return s.record(Event{Kind: "exhaust", Reason: "history_budget"})
			}
			if w.spent() {
				return s.record(Event{Kind: "exhaust", Reason: "budget"})
			}
			w, err = s.record(Event{Kind: "retry"})
			if err != nil {
				return nil, err
			}
			continue
		}
		if step && completed {
			return w, nil
		}
		// Leave space for a completion and a terminal record, even on crash.
		if len(w.Events)+3 > w.Options.MaxEvents {
			return s.record(Event{Kind: "exhaust", Reason: "history_budget"})
		}
		// Reserve the attempt and persist the effect key before dispatch.
		w, err = s.record(Event{Kind: "start", Effect: w.nextEffect()})
		if err != nil {
			return nil, err
		}
		var event Event
		if w.State == Implementing {
			event = e.implement(ctx, base, w)
		} else {
			event = verify(ctx, base, w)
		}
		if ctx.Err() != nil || s.cancelled() {
			if event.Agent != nil {
				event.Agent.Failure = interrupted(ctx).Reason
			} else {
				event = interrupted(ctx)
			}
		}
		w, err = s.record(event)
		if err != nil {
			return nil, err
		}
		completed = true
	}
	return w, nil
}

func failure(err error, reason string) Event {
	if errors.Is(err, workspace.ErrSize) {
		return Event{Kind: "exhaust", Reason: "workspace_budget"}
	}
	return halt(reason)
}

func guard(ctx context.Context, base string, w *Snapshot) error {
	if w.Options.Suite != "" {
		if _, err := proof.Load(w.Options.Suite, w.Options.SuiteDigest); err != nil {
			return err
		}
	}
	revision, err := workspace.Revision(ctx, w.Project)
	if err != nil || revision != w.Revision {
		return errors.New("project revision changed")
	}
	for _, item := range []struct{ path, want string }{{base, w.Source}, {w.Workspace, w.Candidate}} {
		digest, err := workspace.Digest(ctx, item.path, w.Options.MaxBytes)
		if err != nil {
			return err
		}
		if digest != item.want {
			return errors.New("workspace changed")
		}
	}
	return nil
}

const instructions = `You are the implementation agent. Work only in this candidate directory.
Implement the task and add focused unit tests as appropriate. Do not modify existing
tests, policies, CI or verification controls. Do not commit, publish or seek additional
permissions. If a restriction prevents work, report blocked. If requirements are
unclear, report ambiguous. Report verification_defect for a suspected test defect.
Report implemented after editing files. The external verifier decides the outcome.`

func (e Engine) implement(ctx context.Context, base string, w *Snapshot) Event {
	if e.Agent == nil {
		return halt("backend_unavailable")
	}
	o := w.Options
	intent, err := workspace.Intent(base, o.Intent)
	if err != nil {
		return halt("invalid_intent")
	}
	req := agent.Request{WorkflowID: w.ID, TaskID: o.Intent, EffectID: w.InFlight, Workspace: w.Workspace,
		Role: "implementation", Instructions: instructions, Intent: intent, Revision: w.Revision,
		Model: o.Model, Reasoning: o.Reasoning, BackendVersion: o.BackendVersion, Permission: "workspace-write",
		Timeout: o.AgentTimeout, RemainingTokens: o.MaxTokens}
	if req.RemainingTokens > 0 && w.Tokens != nil {
		req.RemainingTokens -= *w.Tokens
	}
	// A second attempt is reachable only after an observed check violation.
	if w.Attempts > 1 && o.RetryModel != "" {
		req.Model = o.RetryModel
	}
	if w.Attempts > 1 && o.RetryReasoning != "" {
		req.Reasoning = o.RetryReasoning
	}
	for _, event := range w.Events {
		if event.Independent != nil {
			for _, obs := range event.Independent.Results {
				if !obs.Passed {
					req.Feedback = "Independent behavior failed for requirement " + obs.Requirement
				}
			}
		}
		for _, check := range event.Checks {
			if check.Status == verification.Failed {
				req.Feedback = check.Name + ": " + check.Detail
			}
		}
	}
	child, cancel := context.WithTimeout(ctx, o.AgentTimeout)
	a, err := e.Agent.Execute(child, req)
	a.Model, a.Reasoning = req.Model, req.Reasoning
	if child.Err() != nil {
		err = child.Err()
	}
	cancel()
	switch {
	case errors.Is(err, context.Canceled):
		a.Failure = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		a.Failure = "timeout"
	case err != nil && a.Failure == "":
		a.Failure = "infrastructure"
	}
	event := Event{Kind: "finish", Effect: w.InFlight, Agent: &a}
	if a.Failure == "" {
		digest, err := workspace.Digest(ctx, w.Workspace, o.MaxBytes)
		if errors.Is(err, workspace.ErrSize) {
			a.Failure = "budget"
		} else if err != nil {
			a.Failure = "invalid_candidate"
		} else {
			event.Digest = digest
		}
	}
	return event
}

func verify(ctx context.Context, base string, w *Snapshot) (event Event) {
	scratch, err := os.MkdirTemp(filepath.Dir(base), ".verify-")
	if err != nil {
		return halt("verification_infrastructure")
	}
	defer func() {
		if os.RemoveAll(scratch) != nil {
			event = halt("cleanup_failed")
		}
	}()
	limit := w.Options.MaxBytes
	digest, err := workspace.Assemble(ctx, base, w.Workspace, scratch, limit)
	if err != nil {
		return failure(err, "invalid_candidate")
	}
	if digest != w.Candidate {
		return halt("snapshot_changed")
	}
	before, err := workspace.Digest(ctx, scratch, limit)
	if err != nil {
		return failure(err, "invalid_candidate")
	}
	if w.State == Baseline && before != w.Source {
		return halt("baseline_mismatch")
	}
	checks, err := verification.GoChecks(w.Policy.Required)
	if err != nil {
		return halt("invalid_policy")
	}
	var results []verification.Result
	var verdict verification.Status
	if w.Options.WorkerImage != "" {
		results, verdict, err = worker.Verify(ctx, scratch, w.Options.WorkerImage, w.Policy)
		if err != nil {
			return halt("worker_unavailable")
		}
	} else {
		results, verdict = verification.Run(ctx, scratch, time.Duration(w.Policy.TimeoutSeconds)*time.Second, checks)
	}
	for i, r := range results {
		if r.Status == verification.Failed {
			diag := strings.ToLower(r.Diagnostic)
			if strings.Contains(diag, "permission denied") || strings.Contains(diag, "operation not permitted") {
				return halt("authorization")
			}
		}
		results[i].Diagnostic = ""
	}
	after, err := workspace.Digest(ctx, scratch, limit)
	if err != nil || before != after {
		return failure(err, "verification_modified_inputs")
	}
	event = Event{Kind: "finish", Effect: w.InFlight, Digest: digest, Checks: results}
	if w.Options.Suite != "" && verdict == verification.Passed {
		suite, err := proof.Load(w.Options.Suite, w.Options.SuiteDigest)
		if err != nil {
			return halt("suite_changed")
		}
		observed, err := suite.Observe(ctx, scratch, w.State == Baseline)
		if err != nil || observed.Source != before {
			return halt("independent_verification_unavailable")
		}
		event.Independent = &observed
	}
	return event
}
