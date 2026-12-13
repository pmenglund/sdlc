//go:build darwin || linux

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
