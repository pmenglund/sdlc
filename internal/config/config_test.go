package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestInitConcurrent(t *testing.T) {
	root := t.TempDir()
	const attempts = 12
	results := make(chan error, attempts)
	for range attempts {
		go func() { results <- Init(root) }()
	}
	wins := 0
	for range attempts {
		err := <-results
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, os.ErrExist):
			t.Errorf("unexpected init error: %v", err)
		}
	}
	if wins != 1 {
		t.Fatalf("expected one creator, got %d", wins)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/demo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err != nil {
		t.Fatal(err)
	}
}

func TestPolicy(t *testing.T) {
	const valid = `{"version":1,"required":["formatting","build","vet","unit","race"],"timeout_seconds":1}`
	if c, err := parse([]byte(valid)); err != nil || len(c.Required) != 5 {
		t.Fatalf("race policy: %v %v", c, err)
	}
	for _, bad := range []string{
		valid + strings.Repeat(" ", maxBytes),
		strings.Replace(valid, `"unit","race"`, `"race","unit"`, 1),
		strings.Replace(valid, `"vet"`, "null", 1),
		strings.Replace(valid, ":1,", ":1e0,", 1),
		strings.Replace(valid, `"race"`, `"race","race"`, 1),
		strings.Replace(valid, `"version"`, `"version":1,"\u0076ersion"`, 1),
		"null", "[]", "",
	} {
		if _, err := parse([]byte(bad)); err == nil {
			t.Errorf("accepted invalid input %.100q", bad)
		}
	}
}

func TestRejectSpecialFiles(t *testing.T) {
	// Populate all other prerequisites so an unrelated error cannot mask a
	// link that was followed or an invalid file that was accepted.
	for _, kind := range []string{"symlink", "fifo", "directory", "linked-module", "linked-dir"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			other := t.TempDir()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			must(Init(other))
			mod := filepath.Join(root, "go.mod")
			if kind == "linked-module" {
				must(os.Symlink(filepath.Join(other, Path), mod))
			} else {
				must(os.WriteFile(mod, []byte("module example.org/demo\n"), 0600))
			}
			target := filepath.Join(root, Path)
			if kind != "linked-dir" {
				must(os.Mkdir(filepath.Join(root, dir), 0700))
			}
			switch kind {
			case "linked-module":
				must(Init(root))
			case "linked-dir":
				must(os.Symlink(filepath.Join(other, dir), filepath.Join(root, dir)))
			case "fifo":
				must(syscall.Mkfifo(target, 0600))
			case "symlink":
				must(os.Symlink(filepath.Join(other, Path), target))
			case "directory":
				must(os.Mkdir(target, 0700))
			}
			if _, err := Load(root); err == nil {
				t.Fatal("accepted special file")
			}
		})
	}
}
