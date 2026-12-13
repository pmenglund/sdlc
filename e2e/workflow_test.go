//go:build linux

package e2e_test

import (
	"encoding/json/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkflowRestart(t *testing.T) {
	f := planWorkflow(t, "changed")
	f.expect(t, 0, "passed", "INITIALIZED", 0, "status")
	f.expect(t, 0, "passed", "IMPLEMENTING", 0, "run", "--step")
	f.expect(t, 0, "passed", "IMPLEMENTING", 0, "status")

	// Each command starts a new process. A checkpoint after backend completion
	// must survive both a status query and a further resume without redispatch.
	root := f.expect(t, 0, "passed", "VERIFYING", 1, "resume", "--step")
	candidate, err := os.ReadFile(filepath.Join(root, "main.go"))
	if err != nil || !strings.Contains(string(candidate), "return quantity * price") {
		t.Fatalf("candidate missing from workflow workspace %q: %v", root, err)
	}
	f.expect(t, 0, "passed", "VERIFYING", 1, "status")
	f.expect(t, 4, "pending", "AWAITING_APPROVAL", 1, "resume")
	f.expect(t, 0, "passed", "AWAITING_APPROVAL", 1, "status")
}

func TestWorkflowNonPass(t *testing.T) {
	for _, tc := range []struct {
		action, status, state string
		code, attempts        int
	}{
		{"unchanged", "blocked", "BLOCKED", 3, 1},
		{"violation", "failed", "FAILED", 1, 2},
		{"denied", "blocked", "BLOCKED", 3, 1},
	} {
		t.Run(tc.action, func(t *testing.T) {
			f := planWorkflow(t, tc.action)
			f.expect(t, tc.code, tc.status, tc.state, tc.attempts, "run")
			f.expect(t, 0, "passed", tc.state, tc.attempts, "status")
		})
	}
}

func TestWorkflowIdleCancellation(t *testing.T) {
	f := planWorkflow(t, "changed")
	f.expect(t, 0, "passed", "CANCELLED", 0, "cancel")
	for _, command := range []string{"run", "resume"} {
		f.p.run(t, 2, "error", command, "--id", "checkout", "--state-dir", f.dir)
		f.expect(t, 0, "passed", "CANCELLED", 0, "status")
	}
}

type workflowFixture struct {
	p                  project
	dir, revision, log string
}

func planWorkflow(t *testing.T, action string) workflowFixture {
	t.Helper()
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	p.write(t, "intent.md", "Reverse the order of the operands in the price multiplication.\n")
	for _, dir := range []string{".github", "acceptance", "e2e"} {
		if err := os.Mkdir(filepath.Join(p.root, dir), 0700); err != nil {
			t.Fatal(err)
		}
		p.write(t, filepath.Join(dir, "protected.txt"), "outside the implementation workspace\n")
	}
	p.git(t, "add", ".")
	p.git(t, "commit", "-m", "Record the working application and task")
	head := strings.TrimSpace(p.git(t, "rev-parse", "HEAD"))

	// An allowlisted PATH prevents accidental fallback to an installed Codex.
	tools := t.TempDir()
	for _, name := range []string{"go", "gofmt", "git"} {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	p.path = tools
	writeFakeCodex(t, tools, action)
	f := workflowFixture{p, t.TempDir(), head, filepath.Join(tools, "calls")}
	if err := os.Chmod(f.dir, 0700); err != nil {
		t.Fatal(err)
	}
	f.expect(t, 0, "passed", "INITIALIZED", 0, "plan", "--max-attempts", "2", "--timeout", "2m", "--agent-timeout", "15s")
	return f
}

func (f workflowFixture) expect(t *testing.T, code int, status, state string, attempts int, command string, flags ...string) string {
	t.Helper()
	args := []string{command, "--id", "checkout", "--state-dir", f.dir, "--format", "json"}
	cmd := f.p.command(t, binary, append(args, flags...)...)
	var out, diag output
	cmd.Stdout, cmd.Stderr = &out, &diag
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code || (code == 0 && err != nil) {
		t.Fatalf("sdlc %s: %v, want exit %d\n%s\n%s", command, err, code, out.text.String(), diag.text.String())
	}
	var result struct {
		Schema   int    `json:"schema_version"`
		Command  string `json:"command"`
		Status   string `json:"status"`
		Workflow struct {
			ID        string `json:"id"`
			State     string `json:"state"`
			Attempts  *int   `json:"attempts"`
			Revision  string `json:"revision"`
			Workspace string `json:"workspace"`
		} `json:"workflow"`
	}
	if err := json.Unmarshal([]byte(out.text.String()), &result); err != nil {
		t.Fatalf("expected a single workflow JSON report: %v\n%s", err, out.text.String())
	}
	w := result.Workflow
	if result.Schema != 1 || result.Command != command || result.Status != status ||
		w.ID != "checkout" || w.State != state || w.Attempts == nil || *w.Attempts != attempts ||
		w.Revision != f.revision || !filepath.IsAbs(w.Workspace) || filepath.Clean(w.Workspace) == f.p.root {
		t.Fatalf("%s: want %s, %s, %d attempts at %s, got %s", command, status, state, attempts, f.revision, out.text.String())
	}
	calls, err := os.ReadFile(f.log)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if string(calls) != strings.Repeat("dispatch\nvalidated\n", attempts) {
		t.Fatalf("%s: expected %d backend dispatches, got %q", command, attempts, calls)
	}
	if changes := f.p.git(t, "status", "--porcelain=v1", "--untracked-files=all"); changes != "" {
		t.Fatalf("%s changed the original repository: %s", command, changes)
	}
	if head := strings.TrimSpace(f.p.git(t, "rev-parse", "HEAD")); head != f.revision {
		t.Fatalf("%s moved HEAD to %s", command, head)
	}
	return w.Workspace
}

// Only tool invocation is simulated. The workflow drives actual Go checks.
func writeFakeCodex(t *testing.T, tools, action string) {
	t.Helper()
	script := `#!/bin/sh
set -eu
if [ "$1" = "--version" ]; then
	echo "codex-cli 0.172.0-alpha.2"
	exit 0
fi
log="${0%/*}/calls"
echo dispatch >> "$log"
[ "$1" = exec ]
case " $* " in *" --json "*) ;; *) exit 21;; esac
case " $* " in *" --ephemeral "*) ;; *) exit 22;; esac
case " $* " in *" --sandbox workspace-write "*|*" --sandbox=workspace-write "*) ;; *) exit 23;; esac
prompt=$(/bin/cat)
[ -n "$prompt" ]
[ -f main.go ]
for path in .git .sdlc .github acceptance e2e; do
	[ ! -e "$path" ]
done
echo validated >> "$log"
printf '{"type":"thread.started","thread_id":"session-%s"}\n' "$$"
echo '{"type":"turn.started"}'
`
	switch action {
	case "changed", "violation":
		source := strings.Replace(appSource, "price * quantity", "quantity * price", 1)
		if action == "violation" {
			source = wrongTotalSource(t, appSource)
		}
		script += "/bin/cat > main.go <<'GO'\n" + source + "GO\n"
	case "denied":
		script += `echo '{"type":"error","message":"permission denied"}'
echo '{"type":"turn.failed","error":{"message":"permission denied"}}'
exit 1
`
	case "unchanged":
		// Declare success without editing anything.
	default:
		t.Fatalf("unknown backend action %q", action)
	}
	script += `echo '{"type":"item.completed","item":{"id":"item_0","type":"agent_message","text":"{\"status\":\"implemented\"}"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":10,"cached_input_tokens":2,"output_tokens":4}}'
`
	if err := os.WriteFile(filepath.Join(tools, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
}
