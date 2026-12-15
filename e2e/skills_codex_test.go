//go:build codexskills && (darwin || linux)

package e2e_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCodexSkillDiscovery queries only the local registry. No login, model
// turn or user configuration is needed. Run with a trusted Codex on PATH.
func TestCodexSkillDiscovery(t *testing.T) {
	p := newProject(t)
	p.run(t, 0, "passed", "init", "--skills")
	home := filepath.Join(p.home, ".codex")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := p.command(t, "codex", "app-server", "--stdio")
	cmd.Env = append(cmd.Env, "CODEX_HOME="+home)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var diag output
	cmd.Stderr = &diag
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		in.Close()
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()

	lines := bufio.NewScanner(io.LimitReader(out, 1<<20))
	lines.Buffer(nil, 256<<10)
	request := func(id int, message string) json.RawMessage {
		t.Helper()
		if _, err := fmt.Fprintln(in, message); err != nil {
			t.Fatal(err)
		}
		for lines.Scan() {
			var response struct {
				ID     int
				Result json.RawMessage
			}
			if err := json.Unmarshal(lines.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if response.ID == id {
				if response.Result == nil {
					t.Fatalf("Codex rejected request %d: %.1024q", id, lines.Text())
				}
				return response.Result
			}
		}
		t.Fatalf("missing response %d: %v", id, lines.Err())
		return nil
	}
	request(1, `{"method":"initialize","id":1,"params":{"clientInfo":{"name":"sdlc_test","version":"1"}}}`)
	if _, err := fmt.Fprintln(in, `{"method":"initialized"}`); err != nil {
		t.Fatal(err)
	}
	cwds, err := json.Marshal([]string{p.root})
	if err != nil {
		t.Fatal(err)
	}
	raw := request(2, fmt.Sprintf(`{"method":"skills/list","id":2,"params":{"cwds":%s,"forceReload":true}}`, cwds))
	in.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Codex exited: %v %.1024q", err, diag.text.String())
	}

	var result struct {
		Data []struct {
			Cwd    string
			Errors []json.RawMessage
			Skills []struct {
				Name, Path, Scope string
				Enabled           bool
				Interface         struct{ DisplayName, ShortDescription, DefaultPrompt string }
			}
		}
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Data) != 1 || result.Data[0].Cwd != p.root || len(result.Data[0].Errors) != 0 {
		t.Fatal("unexpected project or discovery errors in Codex skills/list")
	}
	for _, name := range []string{"sdlc-intent", "sdlc-spec", "sdlc-plan"} {
		found := false
		for _, skill := range result.Data[0].Skills {
			if skill.Name != name || skill.Path != filepath.Join(p.root, skillsRoot, name, "SKILL.md") {
				continue
			}
			ui := skill.Interface
			found = skill.Scope == "repo" && skill.Enabled && ui.DisplayName != "" &&
				ui.ShortDescription != "" && strings.Contains(ui.DefaultPrompt, "$"+name)
		}
		if !found {
			t.Errorf("Codex did not discover enabled repository skill %s with its metadata", name)
		}
	}
}
