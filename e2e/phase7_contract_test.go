//go:build linux

package e2e_test

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
