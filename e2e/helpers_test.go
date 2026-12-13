//go:build darwin || linux

// Package e2e_test exercises sdlc from a downstream user's working directory.
// Only the executable's public interface crosses the process boundary.
package e2e_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const policyPath = ".sdlc/config.json"

const appSource = `package main

import "fmt"

func total(price, quantity int) int { return price * quantity }

func main() { fmt.Println(total(125, 3)) }
`

const appTest = `package main

import "testing"

func TestTotal(t *testing.T) {
	if got := total(125, 3); got != 375 {
		t.Fatalf("total = %d, want 375", got)
	}
}
`

var binary string // Built once before the suite starts.

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "sdlc-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, "sdlc")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binary, "../cmd/sdlc")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	err = cmd.Run()
	cancel()
	code := 1
	if err != nil {
		fmt.Fprintln(os.Stderr, "build sdlc:", err)
	} else {
		code = m.Run()
	}
	if err := os.RemoveAll(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}

type project struct {
	root, home, tmp, cache, path string
}

func newProject(t *testing.T) project {
	t.Helper()
	cache := os.Getenv("GOCACHE")
	if cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		cache = filepath.Join(base, "go-build")
	}
	// Git reports the physical path even when TMPDIR uses macOS's /var link.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	p := project{
		root:  filepath.Join(base, "new checkout"),
		home:  t.TempDir(),
		tmp:   t.TempDir(),
		cache: cache,
		path:  os.Getenv("PATH"),
	}
	if err := os.Mkdir(p.root, 0700); err != nil {
		t.Fatal(err)
	}
	p.git(t, "init", "-q")
	p.goTool(t, "mod", "init", "example.org/checkout")
	p.write(t, "main.go", appSource)
	p.write(t, "main_test.go", appTest)
	return p
}

func (p project) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(p.root, name), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func (p project) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(p.root, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func (p project) command(t *testing.T, tool string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, tool, args...)
	cmd.Dir = p.root
	cmd.WaitDelay = 2 * time.Second
	// No ambient credentials, Git hooks from user config, or network module fetches.
	cmd.Env = []string{
		"HOME=" + p.home, "TMPDIR=" + p.tmp, "PATH=" + p.path, "GOCACHE=" + p.cache,
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
	}
	return cmd
}

func (p project) git(t *testing.T, args ...string) string {
	t.Helper()
	identity := []string{"-c", "user.name=SDLC Test", "-c", "user.email=test@example.invalid"}
	return p.tool(t, "git", append(identity, args...)...)
}

func (p project) goTool(t *testing.T, args ...string) string {
	t.Helper()
	return p.tool(t, "go", args...)
}

func (p project) tool(t *testing.T, name string, args ...string) string {
	t.Helper()
	cmd := p.command(t, name, args...)
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %v: %v\n%s\n%s", name, args, err, out.text.String(), diag.text.String())
	}
	return out.text.String()
}

// Fail a runaway fixture instead of buffering its output indefinitely.
type output struct{ text strings.Builder }

func (o *output) Write(b []byte) (int, error) {
	if len(b)+o.text.Len() > 256<<10 {
		return 0, errors.New("fixture exceeded 256 KiB output limit")
	}
	return o.text.Write(b)
}

type report struct {
	SchemaVersion  int     `json:"schema_version"`
	Command        string  `json:"command"`
	Version        string  `json:"version"`
	BuiltWith      string  `json:"built_with"`
	Status         string  `json:"status"`
	TimeoutSeconds int     `json:"timeout_seconds"`
	Checks         []check `json:"checks"`
	stderr         string
}

type check struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	ExitCode *int   `json:"exit_code"`
	Detail   string `json:"detail"`
}

func (p project) run(t *testing.T, code int, status string, args ...string) report {
	t.Helper()
	return p.invoke(t, nil, code, status, args...)
}

func (p project) invoke(t *testing.T, afterStart func(*os.Process) error, code int, status string, args ...string) report {
	t.Helper()
	if !slices.Contains(args, "--ci") {
		args = append(args, "--format=json")
	}
	cmd := p.command(t, binary, args...)
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if afterStart != nil {
		if err := afterStart(cmd.Process); err != nil {
			_ = cmd.Process.Signal(os.Interrupt)
			_ = cmd.Wait()
			t.Fatal(err)
		}
	}
	err := cmd.Wait()
	if cmd.ProcessState.ExitCode() != code || (code == 0 && err != nil) {
		t.Fatalf("sdlc %v: %v, exit %d, want %d\nstdout %s\nstderr %s", args, err, cmd.ProcessState.ExitCode(), code, out.text.String(), diag.text.String())
	}
	var r report
	if err := json.Unmarshal([]byte(out.text.String()), &r); err != nil {
		t.Fatalf("sdlc %v: expected one JSON report: %v\n%s", args, err, out.text.String())
	}
	r.stderr = diag.text.String()
	if r.SchemaVersion != 1 || r.Command != args[0] || r.Version == "" || r.BuiltWith == "" || r.Status != status {
		t.Fatalf("sdlc %v: want v1 report with status %s, got %+v", args, status, r)
	}
	return r
}

func coreChecks() []string { return []string{"formatting", "build", "vet", "unit"} }

func (p project) verify(t *testing.T, failed string) string {
	t.Helper()
	var r report
	if failed == "" {
		r = p.run(t, 0, "passed", "verify", "--ci")
	} else {
		r = p.run(t, 1, "failed", "verify")
	}
	r.assertChecks(t, coreChecks(), failed)
	return r.stderr
}

// Assert the complete ordered plan, including every check after a non-pass.
func (r report) assertChecks(t *testing.T, names []string, problem string) {
	t.Helper()
	if len(r.Checks) != len(names) || (problem != "" && !slices.Contains(names, problem)) {
		t.Fatalf("expected %v with problem %q, got %+v", names, problem, r)
	}
	stop := slices.Index(names, problem)
	for i, c := range r.Checks {
		want := "passed"
		if i == stop {
			want = r.Status
		} else if stop >= 0 && i > stop {
			want = "skipped"
		}
		if c.Name != names[i] || c.Status != want {
			t.Fatalf("check %d: expected %s %s, got %+v\n%s", i, names[i], want, r.Checks, r.stderr)
		}
		switch want {
		case "passed":
			if c.ExitCode == nil || *c.ExitCode != 0 {
				t.Fatalf("%s passed without a zero exit", c.Name)
			}
		case "failed":
			// gofmt -l lists unformatted files but exits successfully.
			if c.ExitCode == nil || (*c.ExitCode == 0) != (c.Name == "formatting") {
				t.Fatalf("unexpected %s tool exit: %+v", c.Name, c)
			}
		case "skipped", "cancelled", "error":
			// These scenarios were skipped, interrupted, or never launched.
			if c.ExitCode != nil {
				t.Fatalf("%s %s has an unexpected exit code %d", c.Name, want, *c.ExitCode)
			}
		}
	}
}
