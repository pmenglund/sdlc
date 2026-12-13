// Package verification evaluates an ordered set of mandatory observations.
// A completed process can report a violation without an execution error.
package verification

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/runner"
)

type Status string

const (
	Passed    Status = "passed"
	Failed    Status = "failed"
	Error     Status = "error"
	Cancelled Status = "cancelled"
	Skipped   Status = "skipped"
)

type Result struct {
	Name       string   `json:"name"`
	Status     Status   `json:"status"`
	Argv       []string `json:"argv,omitempty"`
	ExitCode   *int     `json:"exit_code,omitempty"`
	DurationMS int64    `json:"duration_ms"`
	Detail     string   `json:"detail,omitempty"`
	Truncated  bool     `json:"output_truncated,omitempty"`
	Diagnostic string   `json:"-"`
}

type Check interface {
	Name() string
	Run(context.Context, string) (Result, error)
}

type command struct {
	name  string
	argv  []string
	probe bool
}

func (c command) Name() string { return c.name }

func (c command) Run(ctx context.Context, dir string) (Result, error) {
	obs, err := runner.Run(ctx, dir, c.argv[0], c.argv[1:]...)
	r := Result{Argv: c.argv, ExitCode: obs.ExitCode, Truncated: obs.Truncated, Diagnostic: obs.Stderr + obs.Stdout}
	if err != nil {
		return r, err
	}
	if *obs.ExitCode != 0 {
		if c.probe {
			return r, fmt.Errorf("%s probe exited %d", c.name, *obs.ExitCode)
		}
		r.Status = Failed
		r.Detail = fmt.Sprintf("%s exited %d", c.argv[0], *obs.ExitCode)
		return r, nil
	}
	r.Status = Passed
	switch c.name {
	case "formatting":
		if obs.Stdout != "" {
			r.Status, r.Detail = Failed, "gofmt listed unformatted files"
		}
	case "go":
		fields := strings.Fields(obs.Stdout)
		if len(fields) < 4 || fields[0] != "go" || fields[1] != "version" || !strings.HasPrefix(fields[2], "go1.") {
			return r, errors.New("unexpected go version response")
		}
		r.Detail = fields[2] + " " + fields[3]
	case "cgo":
		if strings.TrimSpace(obs.Stdout) != "1" {
			return r, errors.New("race requires cgo and a C compiler")
		}
	}
	return r, nil
}

// Arguments returns a copy of the exact invocation for worker validation.
func Arguments(check Check) []string {
	c, ok := check.(command)
	if !ok {
		return nil
	}
	return slices.Clone(c.argv)
}

// GoChecks uses only built-in argv vectors. Unknown checks are never
// silently dropped, even if a caller bypasses configuration validation.
func GoChecks(names []string) ([]Check, error) {
	commands := map[string][]string{
		"formatting": {"gofmt", "-l", "."},
		"build":      {"go", "build", "./..."},
		"vet":        {"go", "vet", "./..."},
		"unit":       {"go", "test", "-count=1", "./..."},
		"race":       {"go", "test", "-race", "-count=1", "./..."},
	}
	checks := make([]Check, 0, len(names))
	for _, name := range names {
		argv, ok := commands[name]
		if !ok {
			return nil, fmt.Errorf("unsupported check %q", name)
		}
		checks = append(checks, command{name, argv, false})
	}
	return checks, nil
}

// Doctor runs gofmt with empty stdin. It never formats project files.
func Doctor(race bool) []Check {
	checks := []Check{command{"go", []string{"go", "version"}, true}, command{"gofmt", []string{"gofmt"}, true}}
	if race {
		checks = append(checks, command{"cgo", []string{"go", "env", "CGO_ENABLED"}, true})
	}
	return checks
}

// Run stops on the first non-pass, leaving a visible entry for every check.
func Run(ctx context.Context, dir string, timeout time.Duration, checks []Check) ([]Result, Status) {
	results := make([]Result, len(checks))
	for i, c := range checks {
		results[i] = Result{Name: c.Name(), Status: Skipped}
	}
	for i, c := range checks {
		start := time.Now()
		child, cancel := context.WithTimeout(ctx, timeout)
		r, err := c.Run(child, dir)
		if child.Err() != nil {
			err = child.Err()
		}
		cancel()
		r.Name = c.Name()
		r.DurationMS = time.Since(start).Milliseconds()
		switch {
		case errors.Is(err, context.Canceled):
			r.Status, r.Detail = Cancelled, "execution cancelled"
		case errors.Is(err, context.DeadlineExceeded):
			r.Status, r.Detail = Error, fmt.Sprintf("timeout after %s", timeout)
		case err != nil:
			r.Status, r.Detail = Error, err.Error()
		case !r.complete():
			r.Status, r.Detail = Error, "incomplete or inconsistent check result"
		}
		results[i] = r
		if r.Status != Passed {
			break
		}
	}
	return results, summary(checks, results)
}

func (r Result) complete() bool {
	if r.ExitCode == nil {
		return false
	}
	// The formatter can find violations and still exit successfully.
	return r.Status == Failed || (r.Status == Passed && *r.ExitCode == 0)
}

func summary(checks []Check, results []Result) Status {
	if len(checks) == 0 || len(results) != len(checks) {
		return Error
	}
	for i, r := range results {
		if r.Name != checks[i].Name() {
			return Error
		}
		switch r.Status {
		case Passed:
			if !r.complete() {
				return Error
			}
		case Failed, Cancelled:
			return r.Status
		default:
			return Error
		}
	}
	return Passed
}
