package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/agent/codex"
	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/governance"
	"github.com/pmenglund/sdlc/internal/measurement"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/workflow"
)

type workflowFlags struct {
	additional                    float64
	approval                      governance.Gate
	strategy                      workflow.Strategy
	other, trace, review, verdict string
	minutes                       int
	enabled, step                 bool
	id, root                      string
	opts                          workflow.Options
}

func (f *workflowFlags) register(fs *flag.FlagSet) {
	switch fs.Name() {
	case "plan":
		o := &f.opts
		fs.StringVar(&o.WorkerImage, "worker-image", "", "pin native checks to a local offline Docker image ID")
		fs.StringVar(&o.RetryModel, "retry-model", "", "model only for verified remediation attempts")
		fs.StringVar(&o.Environment, "environment", "", "worker image ID or digest label")
		fs.IntVar(&o.Sample, "sample-percent", 0, "deterministic audit sample, 0–100 percent")
		fs.IntVar(&o.Quality, "quality-floor", 100, "minimum matched requirement coverage percent, 1–100")
		fs.Float64Var(&o.USDPerHour, "usd-per-hour", 0, "estimated worker price per active hour")
		fs.StringVar(&o.Suite, "suite", "", "external independent suite for baseline and candidate")
		fs.StringVar(&o.SuiteDigest, "digest", "", "approved suite SHA-256")
		fs.StringVar(&o.Intent, "intent", "INTENT.md", "tracked task file relative to the project root")
		fs.IntVar(&o.MaxAttempts, "max-attempts", 2, "maximum implementation turns (1–10)")
		fs.IntVar(&o.MaxEvents, "max-history-events", 64, "maximum journal entries (2–64)")
		fs.IntVar(&o.MaxConcurrent, "max-concurrent", 1, "shared execution slots in this state directory (1–32)")
		fs.DurationVar(&o.Timeout, "timeout", 30*time.Minute, "total duration from planning, at most 24h")
		fs.DurationVar(&o.AgentTimeout, "agent-timeout", 5*time.Minute, "per-turn timeout, at most 1h")
		fs.Int64Var(&o.MaxTokens, "max-tokens", 0, "post-turn input plus output limit (0 disables)")
		fs.Float64Var(&o.MaxCostUSD, "max-cost-usd", 0, "estimated post-turn cost cap (0 disables)")
		fs.Float64Var(&o.USDPerMillion, "usd-per-million", 0, "operator estimate per million input and output tokens")
		fs.Int64Var(&o.MaxBytes, "max-workspace-bytes", 64<<20, "maximum regular file bytes per snapshot")
		fs.StringVar(&o.Model, "model", "", "Codex model (default from backend)")
		fs.StringVar(&o.Reasoning, "reasoning", "medium", "low, medium, high or xhigh")
		fs.StringVar(&o.RetryReasoning, "retry-reasoning", "", "optional higher effort after a failed candidate check")
		fs.StringVar(&o.BackendVersion, "codex-version", codex.DefaultVersion, "required Codex CLI version")
	case "run", "resume":
		fs.BoolVar(&f.step, "step", false, "stop after one external operation")
	case "report":
		fs.Float64Var(&f.additional, "additional-usd", -1, "explicit CI, review and other costs outside this run")
		fs.StringVar(&f.trace, "otlp", "", "write a new private OTLP JSON trace")
	case "audit":
		fs.StringVar(&f.review, "out", "", "new external review record")
		fs.StringVar(&f.verdict, "verdict", "", "reviewer assessment, pass or fail")
		fs.IntVar(&f.minutes, "minutes", 0, "human review time in minutes")
	case "compare":
		fs.StringVar(&f.other, "against", "", "replay workflow ID")
		fs.StringVar(&f.review, "audit", "", "external trial review for a sampled pair")
	case "replay":
		fs.StringVar(&f.other, "new-id", "", "new replay workflow ID")
		fs.StringVar(&f.strategy.Model, "model", "", "initial model override")
		fs.StringVar(&f.strategy.Reasoning, "reasoning", "", "initial effort override")
		fs.StringVar(&f.strategy.RetryModel, "retry-model", "", "optional trial model for retries")
		fs.StringVar(&f.strategy.RetryReasoning, "retry-reasoning", "", "optional higher retry effort")
		fs.Float64Var(&f.strategy.Price, "usd-per-million", -1, "override the original price for this trial")
	case "export":
		fs.StringVar(&f.review, "out", "", "new directory under a private external parent")
	case "benchmark":
		fs.StringVar(&f.other, "ids", "", "comma-separated workflow IDs (1–100)")
		fs.StringVar(&f.id, "accepted-id", "", "selected ID to bind to supplied signed acceptance evidence")
		fs.Float64Var(&f.additional, "additional-usd", -1, "external costs for the entire cohort")
	case "status", "cancel", "inspect":
	default:
		return
	}
	f.enabled = true
	if fs.Name() != "benchmark" {
		fs.StringVar(&f.id, "id", "", "workflow name (required)")
	}
	fs.StringVar(&f.root, "state-dir", "", "absolute private directory (default ~/.local/state/sdlc)")
}

func (f workflowFlags) execute(ctx context.Context, r *report) int {
	cwd, err := os.Getwd()
	if err != nil {
		r.Message = err.Error()
		return execution
	}
	project, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		r.Message = err.Error()
		return execution
	}
	if f.root == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			r.Message = "provide --state-dir"
			return invalid
		}
		f.root = filepath.Join(home, ".local", "state", "sdlc")
	}
	engine := workflow.Engine{Root: f.root, Project: project, Agent: codex.Backend{Home: os.Getenv("CODEX_HOME")}}
	switch r.Command {
	case "plan":
		if f.opts.Quality == 0 {
			r.Message = "quality floor must be positive"
			return invalid
		}
		r.Workflow, err = engine.Create(ctx, f.id, f.opts)
	case "replay":
		r.Workflow, err = engine.Replay(ctx, f.id, f.other, f.strategy)
	case "report", "audit", "compare":
		return f.measure(ctx, r, engine)
	case "benchmark":
		err = f.benchmark(ctx, r, engine)
	case "export":
		r.Digest, err = engine.Export(ctx, f.id, f.review)
		if err == nil {
			r.Message = "Exported verified source " + r.Digest + " for review"
		}
	case "inspect":
		w, err := engine.Status(f.id)
		if err != nil {
			return r.block(ctx, errors.New("cannot inspect workflow, check the ID and private state directory"))
		}
		i := inspect(w)
		r.Inspection = i
		r.Message = fmt.Sprintf("%s  %s  attempts %d\n%s", i.ID, i.State, i.Attempts, i.Guidance)
		if i.FailedCheck != "" {
			r.Message += "\nLast failed check  " + i.FailedCheck
		}
	case "status":
		r.Workflow, err = engine.Status(f.id)
	case "cancel":
		r.Workflow, err = engine.Cancel(ctx, f.id)
	case "run", "resume":
		r.Workflow, err = engine.Run(ctx, f.id, r.Command == "resume", f.step)
	}
	if err != nil {
		r.Message = err.Error()
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			r.Status = verification.Cancelled
			return cancelled
		}
		if r.Command == "export" || r.Command == "benchmark" {
			r.Status = "blocked"
			return execution
		}
		return invalid
	}
	if r.Command == "run" || r.Command == "resume" {
		w := r.Workflow
		r.Message = w.Reason
		switch w.State {
		case workflow.Blocked:
			r.Status = "blocked"
			return execution
		case workflow.Failed:
			r.Status = verification.Failed
			return violation
		case workflow.Cancelled:
			r.Status = verification.Cancelled
			return cancelled
		case workflow.AwaitingApproval:
			r.Status = "pending"
			r.Message = "verification passed, independent approval required"
			return pending
		}
	}
	r.Status = verification.Passed
	return ok
}

func (f workflowFlags) measure(ctx context.Context, r *report, engine workflow.Engine) int {
	w, err := engine.Status(f.id)
	if err != nil {
		r.Message = err.Error()
		return invalid
	}
	switch r.Command {
	case "report":
		m := measurement.Summarize(w)
		if f.hasDecision() {
			err = f.bind(ctx, w, &m)
		}
		if f.additional != -1 && err == nil {
			err = m.IncludeExternal(f.additional)
		}
		if f.trace != "" && err == nil {
			r.Digest, err = measurement.Trace(w, f.trace)
		}
		r.Metrics = &m
		r.Message = fmt.Sprintf("%s  %s  attempts %d  retries %d  verified %d/%d  accepted %d  elapsed %dms", m.ID, m.State, m.Attempts, m.Retries, m.Verified, m.Total, m.Accepted, m.ElapsedMS)
	case "audit":
		var audit measurement.Audit
		audit, err = measurement.Review(w, f.verdict, f.minutes)
		if err == nil {
			r.Digest, err = artifact.Write(f.review, audit)
			r.Audit = &audit
			r.Message = fmt.Sprintf("Recorded %s review for %s", audit.Verdict, audit.Workflow)
		}
	case "compare":
		var trial *workflow.Snapshot
		trial, err = engine.Status(f.other)
		if err == nil {
			r.Comparison, err = measurement.Compare(w, trial, f.review)
		}
		if err == nil {
			c := r.Comparison
			r.Message = fmt.Sprintf("%s and %s  quality floor %d%%  met %t", w.ID, trial.ID, c.QualityFloor, c.QualityMet)
		}
	}
	if err != nil {
		r.Message = err.Error()
		r.Status = "blocked"
		return execution
	}
	r.Status = verification.Passed
	return ok
}

func (f workflowFlags) hasDecision() bool {
	a := f.approval
	return a.RunID != 0 || a.Evidence != "" || a.PolicyPath != "" || a.Suite != "" || a.Revision != "" || a.Base != "" || a.Pin != "" || len(a.Signatures) > 0
}

func (f workflowFlags) bind(ctx context.Context, w *workflow.Snapshot, m *measurement.Metrics) error {
	child, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	stmt, err := f.approval.Decide(child, false)
	if err != nil {
		return err
	}
	return m.Bind(w, stmt.Proof)
}

func (f workflowFlags) benchmark(ctx context.Context, r *report, engine workflow.Engine) error {
	if strings.Count(f.other, ",") >= 100 || f.other == "" {
		return errors.New("provide 1–100 workflow IDs")
	}
	if f.hasDecision() != (f.id != "") {
		return errors.New("provide --accepted-id together with signed evidence")
	}
	var rows []measurement.Metrics
	var selected *workflow.Snapshot
	for id := range strings.SplitSeq(f.other, ",") {
		if err := ctx.Err(); err != nil {
			return err
		}
		w, err := engine.Status(id)
		if err != nil {
			return err
		}
		rows = append(rows, measurement.Summarize(w))
		if w.ID == f.id {
			selected = w
		}
	}
	var external *float64
	if f.additional != -1 {
		external = &f.additional
	}
	if f.id != "" {
		if selected == nil {
			return errors.New("--accepted-id must be in --ids")
		}
		for i := range rows {
			if rows[i].ID == f.id {
				if err := f.bind(ctx, selected, &rows[i]); err != nil {
					return err
				}
				break
			}
		}
	}
	b, err := measurement.Aggregate(rows, external)
	if err != nil {
		return err
	}
	r.Benchmark = b
	r.Message = fmt.Sprintf("%d tasks  %d accepted  %d pending  %d failed  %d blocked  %d cancelled  %d retries  %d/%d verified", b.Tasks, b.Accepted, b.Pending, b.Failed, b.Blocked, b.Cancelled, b.Retries, b.Verified, b.Total)
	return nil
}
