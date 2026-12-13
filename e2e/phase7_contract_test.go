//go:build linux

package e2e_test

import (
	"encoding/json/v2"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPhase7ContractOnboard(t *testing.T) {
	control := newProject(t)
	control.run(t, 0, "passed", "init")
	defaults := control.read(t, policyPath)

	t.Run("yes-and-repeat", func(t *testing.T) {
		p := newProject(t)
		// Record preflight calls while forwarding them to the real tools.
		p.path = t.TempDir()
		for _, tool := range []string{"go", "gofmt"} {
			installToolProbe(t, p.path, tool, `echo "$*" >> "$0.calls"
exec "$0.real" "$@"`, true)
		}
		p.run(t, 0, "passed", "onboard", "--yes")
		if p.read(t, policyPath) != defaults {
			t.Error("onboard and init created different configurations")
		}
		for _, tool := range []string{"go", "gofmt"} {
			if _, err := os.Stat(filepath.Join(p.path, tool+".calls")); err != nil {
				t.Errorf("missing %s preflight: %v", tool, err)
			}
		}

		const custom = `{"version":1,"required":["formatting","build","vet","unit"],"timeout_seconds":42}`
		p.write(t, policyPath, custom)
		p.run(t, 0, "passed", "onboard", "--yes")
		if p.read(t, policyPath) != custom {
			t.Error("repeat onboarding changed an existing valid policy")
		}
	})

	for _, tc := range []struct{ name, input string }{
		{"affirmative", "y\n"},
		{"declined", "n\n"},
		{"eof", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProject(t)
			before := worktree(t, p.root)
			r := phase7Call(t, p, tc.input, "onboard")
			if tc.name == "affirmative" {
				if r.exit != 0 || r.Status != "passed" || p.read(t, policyPath) != defaults {
					t.Fatalf("expected successful onboarding after y: %s", r.output)
				}
			} else if r.exit != 3 || r.Status != "blocked" || !maps.Equal(before, worktree(t, p.root)) {
				t.Fatalf("expected a blocked result with no changes: %s", r.output)
			}
		})
	}

	t.Run("invalid-policy", func(t *testing.T) {
		p := newProject(t)
		p.run(t, 0, "passed", "init")
		const invalid = `{"version":1,"required":["unit"],"timeout_seconds":42}`
		p.write(t, policyPath, invalid)
		r := phase7Call(t, p, "", "onboard", "--yes")
		if !(r.exit == 2 && r.Status == "error" || r.exit == 3 && r.Status == "blocked") {
			t.Fatalf("expected rejection of the weakened policy: %s", r.output)
		}
		if p.read(t, policyPath) != invalid {
			t.Error("onboarding replaced an invalid policy")
		}
	})
}

func TestPhase7ContractInspect(t *testing.T) {
	for _, tc := range []struct {
		state, action string
		attempts      int
	}{
		{"INITIALIZED", "run", 0},
		{"IMPLEMENTING", "resume", 0},
		{"AWAITING_APPROVAL", "review", 1},
		{"BLOCKED", "resolve_authorization", 1},
	} {
		t.Run(tc.state, func(t *testing.T) {
			backend := "changed"
			if tc.state == "BLOCKED" {
				backend = "denied"
			}
			f := planWorkflow(t, backend)
			switch tc.state {
			case "IMPLEMENTING":
				f.expect(t, 0, "passed", tc.state, tc.attempts, "run", "--step")
			case "AWAITING_APPROVAL":
				f.expect(t, 4, "pending", tc.state, tc.attempts, "run")
			case "BLOCKED":
				f.expect(t, 3, "blocked", tc.state, tc.attempts, "run")
			}
			workspace := f.expect(t, 0, "passed", tc.state, tc.attempts, "status")
			state := worktree(t, f.dir)
			original := worktree(t, f.p.root)
			r := phase7Call(t, f.p, "", "inspect", "--id", "checkout", "--state-dir", f.dir)
			i := r.Inspection
			if r.exit != 0 || r.Status != "passed" || i.ID != "checkout" || i.State != tc.state ||
				i.Attempts == nil || *i.Attempts != tc.attempts || i.Next != tc.action || strings.TrimSpace(i.Guidance) == "" {
				t.Fatalf("expected %s after %d attempts with guidance to %s, got %s", tc.state, tc.attempts, tc.action, r.output)
			}
			for _, path := range []string{f.dir, f.p.root, workspace} {
				if strings.Contains(r.output, path) || strings.Contains(i.Guidance, path) {
					t.Error("inspection disclosed a private path")
				}
			}
			if !maps.Equal(state, worktree(t, f.dir)) || !maps.Equal(original, worktree(t, f.p.root)) {
				t.Error("inspection changed the workflow or source checkout")
			}
			// The fixture also verifies the exact external dispatch count.
			f.expect(t, 0, "passed", tc.state, tc.attempts, "status")
		})
	}
}

func TestPhase7ContractExternalGuards(t *testing.T) {
	for _, command := range []string{"worker", "pr-open", "pr-status", "pr-merge"} {
		t.Run(command, func(t *testing.T) {
			p := gateProject(t)
			commitGateProject(t, p, "Create a local checkout without a remote")
			p.path = t.TempDir()
			for _, name := range []string{"docker", "gh", "curl", "wget"} {
				installToolProbe(t, p.path, name, `echo "$0" >> "${0%/*}/calls"
exit 99`, false)
			}
			installToolProbe(t, p.path, "git", `case " $* " in
  *" push "*|*" pull "*|*" fetch "*|*" ls-remote "*) echo "remote git" >> "${0%/*}/calls"; exit 99;;
esac
exec "$0.real" "$@"`, true)
			args := []string{command}
			if command == "worker" {
				args = append(args, "--image", "unpinned:latest")
			}
			p.run(t, 3, "blocked", args...)
			if _, err := os.Stat(filepath.Join(p.path, "calls")); !os.IsNotExist(err) {
				t.Errorf("%s must block before external commands, got marker stat %v", command, err)
			}
		})
	}
}

func installToolProbe(t *testing.T, dir, name, script string, forward bool) {
	t.Helper()
	path := filepath.Join(dir, name)
	if forward {
		real, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, path+".real"); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\nset -eu\n"+script+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
}

type phase7Result struct {
	Schema     int    `json:"schema_version"`
	Command    string `json:"command"`
	Status     string `json:"status"`
	Inspection struct {
		ID       string `json:"id"`
		State    string `json:"state"`
		Attempts *int   `json:"attempts"`
		Next     string `json:"next_action"`
		Guidance string `json:"guidance"`
	} `json:"inspection"`
	exit   int
	output string
}

func phase7Call(t *testing.T, p project, input string, args ...string) phase7Result {
	t.Helper()
	cmd := p.command(t, binary, append(args, "--format=json")...)
	cmd.Stdin = strings.NewReader(input)
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	err := cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() || (cmd.ProcessState.Success() && err != nil) {
		t.Fatalf("sdlc %s did not exit normally: %v", args[0], err)
	}
	var result phase7Result
	if err := json.Unmarshal([]byte(out.text.String()), &result); err != nil ||
		result.Schema != 1 || result.Command != args[0] {
		t.Fatalf("expected a single %s JSON report (exit %d, %v), got %q, stderr %q", args[0], cmd.ProcessState.ExitCode(), err, out.text.String(), diag.text.String())
	}
	result.exit = cmd.ProcessState.ExitCode()
	result.output = out.text.String() + "\n" + diag.text.String()
	return result
}
