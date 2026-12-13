//go:build darwin || linux

// Package acceptance_test verifies only the published executable contract.
package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	configFile = ".sdlc/config.json"
	defaults   = `{"version":1,"required":["formatting","build","vet","unit"],"timeout_seconds":120}`
)

type report struct {
	SchemaVersion int    `json:"schema_version"`
	Command       string `json:"command"`
	Version       string `json:"version"`
	Status        string `json:"status"`
	Checks        []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
}

func TestPhase1(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "sdlc")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "./cmd/sdlc")
	build.Dir = ".."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("cannot build CLI: %v\n%s", err, out)
	}

	t.Run("P1-001", func(t *testing.T) {
		p := fixture(t, binary, "pricing")
		p.json(t, 0, "passed", "init")
		var want, got any
		if err := json.Unmarshal([]byte(defaults), &want); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(p.read(t, configFile), &got); err != nil || !reflect.DeepEqual(want, got) {
			t.Fatalf("init config %v, want %s (decode error %v)", got, defaults, err)
		}

		original := strings.Replace(defaults, "120", "42", 1)
		p.write(t, configFile, original)
		p.json(t, 2, "error", "init")
		if string(p.read(t, configFile)) != original {
			t.Error("init modified existing configuration")
		}

		q := fixture(t, binary, "pricing")
		other := t.TempDir()
		if err := os.Symlink(other, filepath.Join(q.root, ".sdlc")); err != nil {
			t.Fatal(err)
		}
		q.json(t, 2, "error", "init")
		if files, err := os.ReadDir(other); err != nil || len(files) != 0 {
			t.Fatalf("init followed a symlink: %v, %v", files, err)
		}
	})

	t.Run("P1-002", func(t *testing.T) {
		p := fixture(t, binary, "pricing")
		p.tools(t, map[string]string{"go": "echo called >> calls", "gofmt": "echo called >> calls"})
		cases := map[string]string{
			"malformed":         "{",
			"extra-value":       defaults + "{}",
			"unknown":           strings.Replace(defaults, "{", `{"bypass":true,`, 1),
			"wrong-case":        strings.Replace(defaults, "version", "Version", 1),
			"duplicate-key":     strings.Replace(defaults, "{", `{"version":2,`, 1),
			"escaped-duplicate": strings.Replace(defaults, "{", `{"\u0076ersion":1,`, 1),
			"unsupported":       strings.Replace(defaults, `"version":1`, `"version":2`, 1),
			"no-version":        strings.Replace(defaults, `"version":1,`, "", 1),
			"no-required":       `{"version":1,"timeout_seconds":120}`,
			"no-timeout":        strings.Replace(defaults, `,"timeout_seconds":120`, "", 1),
			"missing-check":     strings.Replace(defaults, `,"unit"`, "", 1),
			"duplicate-check":   strings.Replace(defaults, `"unit"`, `"unit","unit"`, 1),
			"extra-check":       strings.Replace(defaults, `"unit"`, `"unit","unknown"`, 1),
			"zero":              strings.Replace(defaults, "120", "0", 1),
			"fraction":          strings.Replace(defaults, "120", "1.5", 1),
			"oversized":         strings.Replace(defaults, "120", "3601", 1),
			"wrong-type":        strings.Replace(defaults, "120", `"120"`, 1),
		}
		for _, name := range slices.Sorted(maps.Keys(cases)) {
			t.Run(name, func(t *testing.T) {
				p.write(t, configFile, cases[name])
				p.json(t, 2, "error", "doctor")
				p.json(t, 2, "error", "verify")
			})
		}
		if _, err := os.Stat(filepath.Join(p.root, "calls")); !os.IsNotExist(err) {
			t.Fatalf("invalid input must stop before tool execution, stat calls: %v", err)
		}
	})

	t.Run("P1-003", func(t *testing.T) {
		p := fixture(t, binary, "pricing")
		p.json(t, 2, "error", "doctor")
		p.json(t, 2, "error", "verify")
		p.write(t, configFile, strings.Replace(defaults, "120", "3600", 1))
		p.json(t, 0, "passed", "doctor")
		if err := os.Rename(filepath.Join(p.root, "go.mod"), filepath.Join(p.root, "moved")); err != nil {
			t.Fatal(err)
		}
		p.json(t, 2, "error", "doctor")
		p.json(t, 2, "error", "verify")
	})

	t.Run("P1-004", func(t *testing.T) {
		t.Run("healthy", func(t *testing.T) {
			p := fixture(t, binary, "pricing")
			p.tools(t, map[string]string{
				"go": `case "$1" in build|vet|test) echo "go $*" >>calls;; esac
exec "$0.real" "$@"`,
				"gofmt": `echo "gofmt $*" >>calls
exec "$0.real" "$@"`,
			})
			p.write(t, configFile, defaults)
			p.json(t, 0, "passed", "verify", "--ci").check(t, "", "")
			want := "gofmt -l .\ngo build ./...\ngo vet ./...\ngo test -count=1 ./...\n"
			if got := string(p.read(t, "calls")); got != want {
				t.Fatalf("ran %q, want %q", got, want)
			}
		})
		for _, tc := range []struct{ name, project, source string }{
			{"formatting", "pricing", "package pricing\nvar  X=1\n"},
			{"build", "pricing", "package pricing\n\nvar X = undefinedName\n"},
			{"vet", "pricing", "package pricing\n\nimport \"fmt\"\n\nfunc logOne() { fmt.Printf(\"%d\", \"one\") }\n"},
			{"unit", "wrong-total", ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				p := fixture(t, binary, tc.project)
				p.write(t, configFile, defaults)
				if tc.source != "" {
					p.write(t, "extra.go", tc.source)
				}
				p.json(t, 1, "failed", "verify").check(t, tc.name, "failed")
				if tc.source != "" && string(p.read(t, "extra.go")) != tc.source {
					t.Error("verification rewrote input")
				}
			})
		}
	})

	t.Run("P1-005", func(t *testing.T) {
		for _, tool := range []string{"go", "gofmt"} {
			t.Run("missing-"+tool, func(t *testing.T) {
				p := fixture(t, binary, "pricing")
				p.write(t, configFile, defaults)
				p.tools(t, map[string]string{tool: ""})
				p.json(t, 3, "error", "doctor")
				r := p.json(t, 3, "error", "verify")
				name := "build"
				if tool == "gofmt" {
					name = "formatting"
				}
				r.check(t, name, "error")
			})
		}
		t.Run("timeout", func(t *testing.T) {
			p := fixture(t, binary, "pricing")
			p.write(t, configFile, strings.Replace(defaults, "120", "1", 1))
			p.tools(t, map[string]string{"gofmt": "echo started >started\nexec /bin/sleep 10"})
			start := time.Now()
			p.json(t, 3, "error", "verify").check(t, "formatting", "error")
			if elapsed := time.Since(start); elapsed >= 8*time.Second || elapsed < 900*time.Millisecond {
				t.Fatalf("unexpected elapsed time with a one second limit: %s", elapsed)
			}
			p.read(t, "started")
		})
		t.Run("interrupt", func(t *testing.T) {
			p := fixture(t, binary, "pricing")
			p.write(t, configFile, defaults)
			p.tools(t, map[string]string{"gofmt": "echo started >started\nexec /bin/sleep 10"})
			p.interrupt = true
			start := time.Now()
			p.json(t, 130, "cancelled", "verify").check(t, "formatting", "cancelled")
			if time.Since(start) >= 8*time.Second {
				t.Error("interrupt did not end verification promptly")
			}
		})
	})

	t.Run("P1-006", func(t *testing.T) {
		p := fixture(t, binary, "pricing")
		version := p.json(t, 0, "passed", "version").Version
		for _, command := range []string{"version", "init", "doctor", "verify"} {
			human := bytes.TrimSpace(p.run(t, 0, command))
			if len(human) == 0 || bytes.HasPrefix(human, []byte("{")) {
				t.Errorf("expected human output for %s, got %q", command, human)
			}
			if command == "version" && !bytes.Contains(human, []byte(version)) {
				t.Errorf("missing version %q in %q", version, human)
			}
		}
		p.write(t, "extra.go", "package pricing\nvar  X=1\n")
		p.json(t, 1, "failed", "verify", "--ci").check(t, "formatting", "failed")
		p.run(t, 2, "version", "--format", "invalid")
		p.run(t, 2, "unknown")
	})
}

type project struct {
	binary, root, path string
	interrupt          bool
}

// fixture copies a self-contained module. The child receives a private HOME,
// a shared Go build cache, and no credentials or ambient Go settings.
func fixture(t *testing.T, binary, name string) project {
	t.Helper()
	p := project{binary: binary, root: t.TempDir(), path: os.Getenv("PATH")}
	if err := os.CopyFS(p.root, os.DirFS(filepath.Join("..", "testdata", name))); err != nil {
		t.Fatal(err)
	}
	return p
}

func (p project) write(t *testing.T, path, content string) {
	t.Helper()
	name := filepath.Join(p.root, path)
	if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func (p project) read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p.root, path))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// tools replaces PATH. Empty bodies simulate unavailable tools, and shell
// scripts can forward unchanged arguments to sibling links to the real tools.
func (p *project) tools(t *testing.T, bodies map[string]string) {
	t.Helper()
	p.path = t.TempDir()
	for _, name := range []string{"go", "gofmt"} {
		dest := filepath.Join(p.path, name)
		if body, replace := bodies[name]; replace {
			if body == "" {
				continue
			}
			if err := os.WriteFile(dest, []byte("#!/bin/sh\n"+body+"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			dest += ".real"
		}
		src, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(src, dest); err != nil {
			t.Fatal(err)
		}
	}
}

func (p project) run(t *testing.T, code int, args ...string) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	cache := os.Getenv("GOCACHE")
	if cache == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		cache = filepath.Join(base, "go-build")
	}
	cmd := exec.CommandContext(ctx, p.binary, args...)
	cmd.Dir = p.root
	cmd.Env = []string{
		"HOME=" + t.TempDir(), "PATH=" + p.path, "GOCACHE=" + cache,
		"GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOENV=off", "CGO_ENABLED=0",
	}
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if p.interrupt {
		sent := false
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(filepath.Join(p.root, "started")); err == nil {
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					t.Error(err)
				}
				sent = true
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !sent {
			t.Error("formatter did not signal readiness for interrupt")
			cancel()
		}
	}
	err := cmd.Wait()
	if cmd.ProcessState.ExitCode() != code || ctx.Err() != nil || (code == 0 && err != nil) {
		t.Fatalf("sdlc %s: %v, exit %d, want %d\nstdout %q\nstderr %q", strings.Join(args, " "), err, cmd.ProcessState.ExitCode(), code, out.Bytes(), diag.Bytes())
	}
	return out.Bytes()
}

func (p project) json(t *testing.T, code int, status string, args ...string) report {
	t.Helper()
	if !slices.Contains(args, "--ci") {
		args = append(args, "--format", "json")
	}
	out := p.run(t, code, args...)
	var r report
	if err := json.Unmarshal(out, &r); err != nil {
		t.Fatalf("expected one JSON result, got %q: %v", out, err)
	}
	if r.SchemaVersion != 1 || r.Command != args[0] || strings.TrimSpace(r.Version) == "" || r.Status != status {
		t.Fatalf("expected schema 1 %s result with version and status %s, got %s", args[0], status, out)
	}
	return r
}

// Require all checks in order, including explicit outcomes for unrun checks.
// Later checks may also fail (e.g. go test runs its own vet after a vet failure).
func (r report) check(t *testing.T, problem, status string) {
	t.Helper()
	names := []string{"formatting", "build", "vet", "unit"}
	if len(r.Checks) != len(names) {
		t.Fatalf("want %v, got %+v", names, r.Checks)
	}
	for i, name := range names {
		c := r.Checks[i]
		if c.Name != name || !slices.Contains([]string{"passed", "failed", "error", "skipped", "cancelled"}, c.Status) {
			t.Fatalf("unexpected check %d: %+v", i, c)
		}
		if name == problem {
			if c.Status != status {
				t.Fatalf("%s should be %s: %+v", name, status, r.Checks)
			}
		} else if problem == "" || i < slices.Index(names, problem) {
			if c.Status != "passed" && !(status == "error" && c.Status == "skipped") {
				t.Fatalf("unexpected result before %q: %+v", problem, r.Checks)
			}
		}
	}
}
