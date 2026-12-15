//go:build darwin || linux

package skills

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/sys/unix"
)

func TestSkillMetadata(t *testing.T) {
	// Limit the shipped YAML to these simple fields. The optional Codex
	// discovery test exercises the actual consumer as well.
	header := regexp.MustCompile(`^---\nname: (sdlc-[a-z]+)\ndescription: [A-Za-z][^:#\n]+\n---\n`)
	ui := regexp.MustCompile(`^interface:\n  display_name: "([^"\\\n]+)"\n  short_description: "([^"\\\n]+)"\n  default_prompt: "([^"\\\n]+)"\n$`)
	for _, stage := range []string{"intent", "spec", "plan"} {
		name := "sdlc-" + stage
		dir := "bundle/" + name + "/"
		doc, err := bundle.ReadFile(dir + "SKILL.md")
		if err != nil {
			t.Fatal(err)
		}
		if fields := header.FindSubmatch(doc); fields == nil || string(fields[1]) != name {
			t.Errorf("invalid frontmatter in %s", name)
		}
		asset := "assets/" + strings.ToUpper(stage) + ".md"
		if !strings.Contains(string(doc), "]("+asset+")") || stock[name+"/"+asset] == nil {
			t.Errorf("%s must link its installed template %s", name, asset)
		}
		metadata, err := bundle.ReadFile(dir + "agents/openai.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if fields := ui.FindSubmatch(metadata); fields == nil || !strings.Contains(string(fields[3]), "$"+name+" ") {
			t.Errorf("invalid Codex interface in %s", name)
		}
	}
}

func TestReleaseContents(t *testing.T) {
	// Every distributed revision must remain recognizable by a later binary.
	if len(stock) != 9 {
		t.Fatalf("expected three files for each skill, got %d", len(stock))
	}
	for name, hashes := range stock {
		data, err := bundle.ReadFile("bundle/" + name)
		if err != nil || len(data) == 0 || len(data) > maxSize || !fs.ValidPath(name) {
			t.Fatalf("invalid bundle entry %q: %v", name, err)
		}
		if !slices.Contains(hashes, digest(data)) {
			t.Errorf("append %s to the history for %s in stock.go", digest(data), name)
		}
	}
}

func TestUpdateStockOnly(t *testing.T) {
	root := t.TempDir()
	if _, err := Apply(t.Context(), root, true); err == nil {
		t.Fatal("updated without an installation")
	}
	if result, err := Apply(t.Context(), root, false); err != nil || result.Created != len(stock) {
		t.Fatalf("install: %+v, %v", result, err)
	}
	// Simulate a newer binary shipping different bytes at every path.
	next := fstest.MapFS{}
	for name := range stock {
		next["bundle/"+name] = &fstest.MapFile{Data: []byte("new " + name)}
	}
	edited := directory + "sdlc-intent/SKILL.md"
	other, err := bundle.ReadFile("bundle/sdlc-spec/SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, edited), other, 0600); err != nil {
		t.Fatal(err)
	}
	large := directory + "sdlc-spec/assets/SPEC.md"
	if err := os.WriteFile(filepath.Join(root, large), []byte(strings.Repeat("a", maxSize+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := apply(t.Context(), root, next, false); err != nil || result.Updated != 0 || len(result.Preserved) != len(stock) {
		t.Fatalf("reinstall: %+v, %v", result, err)
	}
	result, err := apply(t.Context(), root, next, true)
	if err != nil || result.Updated != len(stock)-2 || !slices.Equal(result.Preserved, []string{edited, large}) {
		t.Fatalf("upgrade: %+v, %v", result, err)
	}
	for name := range stock {
		got, err := os.ReadFile(filepath.Join(root, directory, name))
		want := "new " + name
		switch directory + name {
		case edited:
			want = string(other)
		case large:
			want = strings.Repeat("a", maxSize+1)
		}
		if err != nil || string(got) != want {
			t.Errorf("unexpected file after upgrade %s: %v", name, err)
		}
	}
	if result, err := apply(t.Context(), root, next, true); err != nil || result.Created+result.Updated != 0 {
		t.Fatalf("repeated upgrade: %+v, %v", result, err)
	}
}

func TestRejectUnsafeDestinations(t *testing.T) {
	for _, kind := range []string{"fifo", "hardlink", "directory", "linked-assets"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			skill := filepath.Join(root, directory, "sdlc-spec")
			if err := os.MkdirAll(skill, 0700); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(skill, "SKILL.md")
			var err error
			switch kind {
			case "fifo":
				err = unix.Mkfifo(name, 0600)
			case "hardlink":
				from := filepath.Join(root, "mine")
				if err := os.WriteFile(from, []byte("mine"), 0600); err != nil {
					t.Fatal(err)
				}
				err = os.Link(from, name)
			case "directory":
				err = os.Mkdir(name, 0700)
			case "linked-assets":
				err = os.Symlink(t.TempDir(), filepath.Join(skill, "assets"))
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Apply(t.Context(), root, false); err == nil {
				t.Fatal("unsafe path accepted")
			}
			if _, err := os.Lstat(filepath.Join(root, directory, "sdlc-intent")); !os.IsNotExist(err) {
				t.Fatalf("wrote before checking all destinations: %v", err)
			}
		})
	}
}

func TestCancelAndLock(t *testing.T) {
	root := t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Apply(ctx, root, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if _, err := Apply(t.Context(), root, false); !errors.Is(err, unix.EWOULDBLOCK) {
		t.Fatalf("expected busy lock: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(root, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("unexpected write: %v", err)
	}
}

func TestPublishPreservesConcurrentEdit(t *testing.T) {
	root := t.TempDir()
	dir, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer dir.Close()
	const rel = directory + "sdlc-plan/SKILL.md"
	name := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("local edit"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, before := range []string{"", digest([]byte("original"))} {
		if err := publish(int(dir.Fd()), change{rel, []byte("new"), before, 0600}); err == nil {
			t.Fatal("unexpected overwrite")
		}
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "local edit" {
		t.Fatalf("lost edit: %v", err)
	}
	if files, err := os.ReadDir(filepath.Dir(name)); err != nil || len(files) != 1 {
		t.Fatalf("temporary file leaked: %v, %v", files, err)
	}
}
