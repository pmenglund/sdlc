package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/skills"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/worker"
	"github.com/pmenglund/sdlc/internal/workflow"
	"github.com/pmenglund/sdlc/internal/workspace"
)

func (r *report) block(ctx context.Context, err error) int {
	r.Message = err.Error()
	if errors.Is(ctx.Err(), context.Canceled) {
		r.Status = verification.Cancelled
		return cancelled
	}
	r.Status = "blocked"
	return execution
}

func (r *report) applySkills(ctx context.Context, update bool) int {
	result, err := skills.Apply(ctx, ".", update)
	if r.Message != "" {
		r.Message = strings.TrimSuffix(r.Message, ".") + ". "
	}
	if err != nil {
		r.Message += "Repository skill setup failed. " + err.Error()
		if r.Command == "init" || r.Command == "onboard" {
			r.Message += ". Fix the problem and retry with sdlc skills install."
		}
		if ctx.Err() != nil {
			r.Status = verification.Cancelled
			return cancelled
		}
		r.Status = verification.Error
		return invalid
	}
	r.Status = verification.Passed
	switch {
	case result.Created+result.Updated > 0:
		r.Message += fmt.Sprintf("Installed %d files and updated %d in .agents/skills (sdlc %s).", result.Created, result.Updated, r.Version)
	case len(result.Preserved) == 0:
		r.Message += "Repository skills already match the bundled versions."
	default:
		r.Message += "No skill files changed."
	}
	if len(result.Preserved) > 0 {
		r.Message += " Preserved " + strings.Join(result.Preserved, ", ")
	}
	return ok
}

func confirm(in *bufio.Reader, diag io.Writer, prompt string) bool {
	fmt.Fprint(diag, prompt+" [y/N] ")
	line, err := in.ReadSlice('\n')
	answer := strings.TrimSpace(string(line))
	return err == nil && (strings.EqualFold(answer, "yes") || strings.EqualFold(answer, "y"))
}

func (r *report) onboard(ctx context.Context, yes, withSkills bool, in io.Reader, diag io.Writer) int {
	if info, err := os.Lstat("go.mod"); err != nil || !info.Mode().IsRegular() {
		return r.block(ctx, errors.New("run onboard from a Go module root with a regular go.mod"))
	}
	answers := bufio.NewReaderSize(in, 64)
	if !yes && !confirm(answers, diag, "Check Go tools and create .sdlc/config.json if absent?") {
		return r.block(ctx, errors.New("onboarding declined, no files created"))
	}
	if ctx.Err() != nil {
		return r.block(ctx, ctx.Err())
	}
	if err := config.Init("."); err != nil && !errors.Is(err, os.ErrExist) {
		return r.block(ctx, err)
	}
	code := r.execute(ctx)
	if code == ok {
		r.Message = "Go tools and policy ready. Run sdlc verify in a trusted checkout."
		if runtime.GOOS == "linux" {
			r.Message += " To use a clean commit in Docker, run sdlc worker --image <approved-id>."
		}
		if withSkills || (!yes && confirm(answers, diag, "Install Codex skills for intent, specification and planning in .agents/skills?")) {
			return r.applySkills(ctx, false)
		}
	}
	return code
}

func (r *report) worker(ctx context.Context, image string) int {
	if err := worker.Validate(image); err != nil {
		return r.block(ctx, err)
	}
	scratch, err := os.MkdirTemp("", "sdlc-worker-")
	if err != nil {
		return r.block(ctx, err)
	}
	defer os.RemoveAll(scratch)
	dir := filepath.Join(scratch, "source")
	snapshot, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	rev, err := workspace.Revision(snapshot, ".")
	if err == nil {
		err = workspace.Snapshot(snapshot, ".", rev, dir, 64<<20)
	}
	if err != nil {
		return r.block(ctx, err)
	}
	policy, err := config.Load(dir)
	if err != nil {
		return r.block(ctx, err)
	}
	r.Digest, err = workspace.Digest(snapshot, dir, 64<<20)
	if err != nil {
		return r.block(ctx, err)
	}
	r.Checks, r.Status, err = worker.Verify(ctx, dir, image, policy)
	if err != nil {
		return r.block(ctx, err)
	}
	if r.Status != verification.Passed {
		return violation
	}
	r.Message = "Offline worker verified " + rev + " with " + image
	return ok
}

type inspection struct {
	ID          string         `json:"id"`
	State       workflow.State `json:"state"`
	Attempts    int            `json:"attempts"`
	Next        string         `json:"next_action"`
	Guidance    string         `json:"guidance"`
	FailedCheck string         `json:"failed_check,omitempty"`
}

func inspect(w *workflow.Snapshot) *inspection {
	i := &inspection{ID: w.ID, State: w.State, Attempts: w.Attempts}
	for _, event := range w.Events {
		if event.Kind == "start" && strings.HasPrefix(event.Effect, "verify-") {
			i.FailedCheck = ""
		}
		for _, check := range event.Checks {
			if check.Status == verification.Failed || check.Status == verification.Error {
				i.FailedCheck = check.Name
			}
		}
		if event.Independent != nil {
			for _, obs := range event.Independent.Results {
				if !obs.Passed {
					i.FailedCheck = "independent"
				}
			}
		}
	}
	switch {
	case w.InFlight != "":
		i.Next, i.Guidance = "observe", "An operation is in flight. Check the worker before attempting recovery. Never repeat an uncertain dispatch."
	case w.State == workflow.Initialized:
		i.Next, i.Guidance = "run", "Run sdlc run --id "+i.ID+" --step to check the original revision."
	case w.State == workflow.AwaitingApproval:
		i.Next, i.Guidance = "review", "Use sdlc export --id "+i.ID+" --out <new-private-directory> for independent review."
	case !w.State.Stopped():
		i.Next, i.Guidance = "resume", "Use sdlc resume --id "+i.ID+" --step on the approved worker. An implementation step may incur charges."
	case w.Reason == "authorization":
		i.Next, i.Guidance = "resolve_authorization", "Stop and ask the operator to review permissions, service access and the dedicated login before a new plan."
	case w.Reason == "worker_unavailable":
		i.Next, i.Guidance = "check_worker", "Check the image ID, Docker availability, dependencies and resource limits. Do not fall back to host execution."
	case w.Reason == "unknown_effect_outcome":
		i.Next, i.Guidance = "reconcile", "Audit the interrupted operation and any charges before creating a new plan."
	case w.Reason == "baseline_failed":
		i.Next, i.Guidance = "repair_baseline", "Reproduce the failed baseline in isolation and fix it before planning again."
	case w.Reason == "budget" || w.Reason == "attempts_exhausted" || w.Reason == "deadline" || w.Reason == "history_budget" || w.Reason == "workspace_budget":
		i.Next, i.Guidance = "review_limits", "Review the failed checks and spending with sdlc report. A new plan requires an approved budget."
	case w.State == workflow.Cancelled:
		i.Next, i.Guidance = "replan", "Confirm the worker has stopped before creating a new plan."
	default:
		i.Next, i.Guidance = "investigate", "Review sdlc status privately. Recheck the pinned tooling, original revision, suite and candidate integrity before replanning."
	}
	return i
}
