// Package cli translates the executable contract to the project services.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/governance"
	"github.com/pmenglund/sdlc/internal/measurement"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/workflow"
)

const validationUsage = `Usage: sdlc <command> [--format text|json]

  onboard     Confirm setup and offer skills (--yes for policy only, --yes --skills for both)
  init        Create .sdlc/config.json without overwriting [--skills]
  skills      Install missing files or refresh stock versions (skills install | skills update)
  doctor      Check configuration, module root and tool availability
  verify      Run required Go checks (--ci selects JSON)
  version     Show the installed sdlc version
`

const linuxUsage = `
  worker      Verify a clean commit in offline Docker (--image sha256:...)
  inspect     Summarize a workflow and suggest the next action (--id NAME)
  plan        Snapshot a committed Go project and task (--id NAME [--intent INTENT.md])
  run         Start a plan (--id NAME [--step])
  resume      Continue at a durable checkpoint (--id NAME [--step])
  status      Show workflow state and history (--id NAME)
  cancel      Stop an active or idle workflow (--id NAME)

  export      Assemble a verified candidate for review (--id NAME --out DIR)
  benchmark   Aggregate stopped workflows (--ids ID,ID,...)

  generate    Generate an independent suite from an external specification
  check       Check exact Git revisions against a pinned black-box suite

  architecture  Check direct package imports against external rules
  risk          Classify changes between two exact revisions

  evidence    Collect independent observations under an external policy
  endorse     Sign a reviewed evidence digest as an authorized issuer
  accept      Check signed decisions and reproduce verification
  merge       Authorized fast-forward of an approved bare repository

  pr-open     Create or reuse an approved GitHub branch and pull request
  pr-status   Inspect protected CI for an exact pull request
  pr-merge    Merge after signed acceptance and protected CI

  report      Measure workflow results and optionally export an OTLP trace
  replay      Plan an experiment from an existing workflow
  compare     Compare a completed replay with its original
  audit       Record an independent review of a sampled workflow

Workflow commands accept --state-dir /private/path. Use plan --help for limits.
Run and resume can invoke Codex. Pending human review returns exit 4.
`

func usage() string {
	commands := validationUsage
	if runtime.GOOS == "linux" {
		commands += linuxUsage
	}
	return commands + `
Run from a Go module root. Verification executes code as your user.
Use only trusted projects or an externally isolated worker.
`
}

const (
	ok        = 0
	violation = 1
	invalid   = 2
	execution = 3
	pending   = 4
	cancelled = 130
)

type report struct {
	Pull           *governance.PullResult  `json:"pull_request,omitempty"`
	Inspection     *inspection             `json:"inspection,omitempty"`
	Benchmark      *measurement.Benchmark  `json:"benchmark,omitempty"`
	Metrics        *measurement.Metrics    `json:"metrics,omitempty"`
	Comparison     *measurement.Comparison `json:"comparison,omitempty"`
	Audit          *measurement.Audit      `json:"audit,omitempty"`
	Risk           string                  `json:"risk,omitempty"`
	Changes        []governance.Change     `json:"changes,omitempty"`
	Evidence       *proof.Evidence         `json:"evidence,omitempty"`
	Digest         string                  `json:"digest,omitempty"`
	SchemaVersion  int                     `json:"schema_version"`
	Command        string                  `json:"command"`
	Version        string                  `json:"version"`
	GoVersion      string                  `json:"built_with"`
	Status         verification.Status     `json:"status"`
	Message        string                  `json:"message,omitempty"`
	TimeoutSeconds int                     `json:"timeout_seconds,omitempty"`
	Checks         []verification.Result   `json:"checks,omitempty"`
	Workflow       *workflow.Snapshot      `json:"workflow,omitempty"`
}

var releaseVersion string

func version() string {
	if releaseVersion != "" {
		return releaseVersion
	}
	if info, ok := debug.ReadBuildInfo(); ok && strings.HasPrefix(info.Main.Version, "v") {
		return info.Main.Version
	}
	return "0.1.0-dev"
}

func Run(ctx context.Context, args []string, out, diag io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(diag, usage())
		return invalid
	}
	switch args[0] {
	case "help", "--help", "-h":
		fmt.Fprint(out, usage())
		return ok
	}
	r := report{SchemaVersion: 1, Command: args[0], Version: version(), GoVersion: runtime.Version(), Status: verification.Error}
	fs := flag.NewFlagSet(r.Command, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	format := fs.String("format", "", "text or json")
	var yes, withSkills bool
	var image string
	if r.Command == "init" || r.Command == "onboard" {
		fs.BoolVar(&withSkills, "skills", false, "install the bundled intent, spec and plan skills in .agents/skills")
	}
	if r.Command == "onboard" {
		fs.BoolVar(&yes, "yes", false, "confirm setup without prompting")
	}
	if r.Command == "worker" {
		fs.StringVar(&image, "image", "", "approved local Docker image SHA-256 ID")
	}
	var ci bool
	if r.Command == "verify" {
		fs.BoolVar(&ci, "ci", false, "emit JSON")
	}
	var wf workflowFlags
	wf.register(fs)
	var gate gateFlags
	gate.register(fs)
	unsupported := runtime.GOOS != "linux" && (wf.enabled || gate.enabled || r.Command == "worker")
	flags := args[1:]
	var action string
	if r.Command == "skills" && len(flags) > 0 && !strings.HasPrefix(flags[0], "-") {
		action, flags = flags[0], flags[1:]
	}
	err := fs.Parse(flags)
	if errors.Is(err, flag.ErrHelp) && !unsupported {
		fmt.Fprint(out, usage())
		fs.SetOutput(out)
		fs.PrintDefaults()
		return ok
	}

	code := invalid
	switch {
	case unsupported:
		r.Message = r.Command + " requires Linux. Use sdlc verify for local validation."
	case err != nil:
		r.Message = err.Error()
	case r.Command == "skills" && action != "install" && action != "update":
		r.Message = "usage: sdlc skills install|update [--format text|json]"
	case fs.NArg() != 0:
		r.Message = "unexpected positional arguments"
	case *format != "" && *format != "text" && *format != "json":
		r.Message = "--format must be text or json"
	case ci && *format == "text":
		r.Message = "--ci requires JSON output"
	default:
		if r.Command == "onboard" {
			code = r.onboard(ctx, yes, withSkills, os.Stdin, diag)
		} else if r.Command == "skills" {
			code = r.applySkills(ctx, action == "update")
		} else if r.Command == "worker" {
			code = r.worker(ctx, image)
		} else if gate.enabled {
			code = gate.execute(ctx, &r)
		} else if wf.enabled {
			wf.approval = gate.gate
			code = wf.execute(ctx, &r)
		} else {
			code = r.execute(ctx)
			if code == ok && r.Command == "init" && withSkills {
				code = r.applySkills(ctx, false)
			}
		}
	}
	r.diagnostics(diag, ci)
	if code != ok && r.Message != "" {
		fmt.Fprintf(diag, "sdlc: %s\n", r.Message)
	}
	if err := r.write(out, ci || *format == "json"); err != nil {
		fmt.Fprintf(diag, "sdlc: write result: %v\n", err)
		return execution
	}
	return code
}

func (r *report) execute(ctx context.Context) int {
	switch r.Command {
	case "version":
		r.Status, r.Message = verification.Passed, "sdlc "+r.Version+" ("+r.GoVersion+")"
		return ok
	case "init":
		if err := config.Init("."); err != nil {
			r.Message = err.Error()
			return invalid
		}
		r.Status, r.Message = verification.Passed, "Created "+config.Path
		return ok
	case "doctor", "verify", "onboard":
		// Both commands validate the same inputs before starting tools.
	default:
		r.Message = "unknown command (see sdlc --help)"
		return invalid
	}
	c, err := config.Load(".")
	if err != nil {
		r.Message = err.Error()
		return invalid
	}
	var checks []verification.Check
	if r.Command == "doctor" || r.Command == "onboard" {
		checks = verification.Doctor(slices.Contains(c.Required, "race"))
	} else {
		checks, err = verification.GoChecks(c.Required)
		if err != nil {
			r.Message = err.Error()
			return invalid
		}
	}
	r.TimeoutSeconds = c.TimeoutSeconds
	r.Checks, r.Status = verification.Run(ctx, ".", time.Duration(c.TimeoutSeconds)*time.Second, checks)
	switch r.Status {
	case verification.Passed:
		return ok
	case verification.Failed:
		return violation
	case verification.Cancelled:
		return cancelled
	default:
		return execution
	}
}

func (r report) diagnostics(diag io.Writer, ci bool) {
	for _, check := range r.Checks {
		if check.Status == verification.Passed || check.Status == verification.Skipped {
			continue
		}
		fmt.Fprintf(diag, "%s: %s\n", check.Name, check.Detail)
		if ci || check.Diagnostic == "" {
			continue
		}
		// Quote control characters in untrusted tool output.
		for line := range strings.Lines(check.Diagnostic) {
			fmt.Fprintf(diag, "  | %q\n", strings.TrimSuffix(line, "\n"))
		}
		if check.Truncated {
			fmt.Fprintln(diag, "  | output truncated")
		}
	}
}

func (r report) write(out io.Writer, machine bool) error {
	if machine {
		return json.NewEncoder(out).Encode(r)
	}
	var text strings.Builder
	if w := r.Workflow; w != nil {
		fmt.Fprintf(&text, "%s  %s  attempts %d/%d\nRevision   %s\nCandidate  %s\n", w.ID, w.State, w.Attempts, w.Options.MaxAttempts, w.Revision, w.Workspace)
		if w.InFlight != "" {
			fmt.Fprintf(&text, "In flight  %s\n", w.InFlight)
		}
		for _, event := range w.Events {
			if event.Agent != nil {
				fmt.Fprintf(&text, "%-14s %s %s (%dms)\n", event.Effect, event.Agent.Status, event.Agent.Failure, event.Agent.DurationMS)
			}
			for _, c := range event.Checks {
				fmt.Fprintf(&text, "%-14s %-12s %s\n", event.Effect, c.Name, c.Status)
			}
		}
		if w.Reason != "" {
			fmt.Fprintf(&text, "Reason     %s\n", w.Reason)
		}
	}
	if r.Status == verification.Passed && r.Message != "" {
		fmt.Fprintln(&text, r.Message)
	}
	for _, c := range r.Checks {
		fmt.Fprintf(&text, "%-12s %-10s %dms", c.Name, c.Status, c.DurationMS)
		if c.Status == verification.Passed && c.Detail != "" {
			fmt.Fprintf(&text, "  %s", c.Detail)
		}
		text.WriteByte('\n')
	}
	if len(r.Checks) > 0 {
		fmt.Fprintf(&text, "%s %s\n", r.Command, r.Status)
	}
	_, err := io.WriteString(out, text.String())
	return err
}
