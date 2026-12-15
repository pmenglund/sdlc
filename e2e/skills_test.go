//go:build darwin || linux

package e2e_test

import (
	"encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const skillsRoot = ".agents/skills"

func bundledSkills(t *testing.T, p project) map[string]string {
	t.Helper()
	files := make(map[string]string)
	for _, stage := range []string{"intent", "spec", "plan"} {
		name := "sdlc-" + stage
		dir := filepath.Join(skillsRoot, name)
		for _, file := range []string{"SKILL.md", "assets/" + strings.ToUpper(stage) + ".md", "agents/openai.yaml"} {
			path := filepath.Join(dir, file)
			content := p.read(t, path)
			if strings.TrimSpace(content) == "" {
				t.Errorf("empty skill file %s", path)
			}
			files[path] = content
		}
		doc := files[filepath.Join(dir, "SKILL.md")]
		header, body, ok := strings.Cut(doc, "\n---\n")
		var skillName, description string
		for line := range strings.SplitSeq(header, "\n") {
			key, value, _ := strings.Cut(line, ":")
			switch key {
			case "name":
				skillName = strings.Trim(strings.TrimSpace(value), "\"'")
			case "description":
				description = strings.TrimSpace(value)
			}
		}
		if !ok || !strings.HasPrefix(header, "---\n") || strings.TrimSpace(body) == "" ||
			skillName != name || description == "" {
			t.Errorf("expected frontmatter identifying %s and a nonempty skill body", name)
		}
	}
	return files
}

func TestSkillsSetup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		args  []string
		input string
		want  bool
	}{
		{"init", []string{"init"}, "", false},
		{"init-opt-in", []string{"init", "--skills"}, "", true},
		{"unattended", []string{"onboard", "--yes"}, "", false},
		{"unattended-opt-in", []string{"onboard", "--yes", "--skills"}, "", true},
		{"accepted", []string{"onboard"}, "y\ny\n", true},
		{"declined", []string{"onboard"}, "y\nn\n", false},
		{"eof-after-setup", []string{"onboard"}, "y\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProject(t)
			r := phase7Call(t, p, tc.input, tc.args...)
			if r.exit != 0 || r.Status != "passed" || p.read(t, policyPath) == "" {
				t.Fatalf("setup failed: %s", r.output)
			}
			if tc.input != "" && !strings.Contains(strings.ToLower(r.output), "skill") {
				t.Errorf("interactive setup did not mention the skills choice: %s", r.output)
			}
			if tc.want {
				bundledSkills(t, p)
			} else if _, err := os.Lstat(filepath.Join(p.root, ".agents")); !os.IsNotExist(err) {
				t.Errorf("expected policy-only setup, got .agents lookup error %v", err)
			}
			for path := range worktree(t, p.root) {
				if strings.EqualFold(path, "INTENT.md") || strings.EqualFold(path, "SPEC.md") || strings.EqualFold(path, "PLAN.md") {
					t.Errorf("setup created authoring document %s", path)
				}
			}
		})
	}
}

func TestSkillsMaintenance(t *testing.T) {
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	policy := p.read(t, policyPath)
	raw := p.tool(t, binary, "skills", "install", "--format", "json")
	var r report
	if err := json.Unmarshal([]byte(raw), &r); err != nil || r.SchemaVersion != 1 || r.Command != "skills" || r.Status != "passed" {
		t.Fatalf("expected a successful skills report, got %q (%v)", raw, err)
	}
	original := bundledSkills(t, p)
	before := worktree(t, p.root)
	p.run(t, 0, "passed", "skills", "install")
	if !maps.Equal(before, worktree(t, p.root)) {
		t.Fatal("repeat installation changed the worktree")
	}

	const edited = skillsRoot + "/sdlc-intent/SKILL.md"
	const extra = skillsRoot + "/sdlc-intent/team.md"
	const missing = skillsRoot + "/sdlc-plan/assets/PLAN.md"
	const custom = "Team instructions\n"
	p.write(t, edited, original[edited]+custom)
	p.write(t, extra, custom)
	before = worktree(t, p.root)
	p.run(t, 0, "passed", "skills", "install")
	if !maps.Equal(before, worktree(t, p.root)) {
		t.Fatal("repeat installation changed local customizations")
	}
	if err := os.Remove(filepath.Join(p.root, missing)); err != nil {
		t.Fatal(err)
	}
	update := phase7Call(t, p, "", "skills", "update")
	if update.exit != 0 || update.Status != "passed" || !strings.Contains(update.output, "sdlc-intent") {
		t.Fatalf("expected a successful update identifying the customized skill: %s", update.output)
	}
	original[edited] += custom
	if !maps.Equal(original, bundledSkills(t, p)) || p.read(t, extra) != custom || p.read(t, policyPath) != policy {
		t.Fatal("update must restore the missing template and preserve local content and policy")
	}
}

func TestSkillsRejectLinks(t *testing.T) {
	for _, path := range []string{".agents", skillsRoot, skillsRoot + "/sdlc-spec", skillsRoot + "/sdlc-spec/SKILL.md"} {
		t.Run(path, func(t *testing.T) {
			p := newProject(t)
			p.run(t, 0, "passed", "init")
			link := filepath.Join(p.root, path)
			target := t.TempDir()
			action := "install"
			if strings.HasSuffix(path, "/SKILL.md") {
				action = "update"
				p.run(t, 0, "passed", "skills", "install")
				target = filepath.Join(target, "outside.md")
				if err := os.Rename(link, target); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.MkdirAll(filepath.Dir(link), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			before := worktree(t, target)
			r := phase7Call(t, p, "", "skills", action)
			if r.exit == 0 || r.Status == "passed" {
				t.Fatalf("accepted a link at %s: %s", path, r.output)
			}
			if got, err := os.Readlink(link); err != nil || got != target || !maps.Equal(before, worktree(t, target)) {
				t.Errorf("changed the link or its target at %s", path)
			}
		})
	}
}

func TestSkillsUsage(t *testing.T) {
	p := newProject(t)
	p.run(t, 0, "passed", "init")
	before := worktree(t, p.root)
	for _, args := range [][]string{{"skills"}, {"skills", "unknown"}, {"skills", "install", "extra"}, {"skills", "update", "--unknown"}} {
		cmd := p.command(t, binary, args...)
		if err := cmd.Run(); err == nil || cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
			t.Errorf("expected nonzero exit for %v, got %v", args, err)
		}
	}
	if !maps.Equal(before, worktree(t, p.root)) {
		t.Error("malformed skills commands modified the worktree")
	}
}

func TestSkillsSample(t *testing.T) {
	p := newProject(t)
	sample := p
	sample.tmp = filepath.Dir(p.root)
	sample.root = ".."
	sample.root = strings.TrimSuffix(sample.tool(t, "./scripts/sample-repo.sh"), "\n")
	rel, err := filepath.Rel(sample.tmp, sample.root)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		t.Fatalf("expected a sample under %q, got %q", sample.tmp, sample.root)
	}
	files := bundledSkills(t, sample)
	args := []string{"ls-files", "--error-unmatch", "--"}
	for file := range files {
		args = append(args, file)
	}
	sample.git(t, args...)
	p.run(t, 0, "passed", "init", "--skills")
	if !maps.Equal(files, bundledSkills(t, p)) {
		t.Fatal("tracked sample skills differ from the installed bundle")
	}
	sample.git(t, "diff", "--exit-code", "main", "broken", "--", skillsRoot)
	sample.git(t, "switch", "broken")
	sample.git(t, args...)
	if !maps.Equal(files, bundledSkills(t, sample)) {
		t.Fatal("tracked sample skills on broken differ from main")
	}
}
