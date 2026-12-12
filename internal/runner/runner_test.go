package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEnvironment(t *testing.T) {
	t.Setenv("SDLC_DUMMY_CREDENTIAL", "fake")
	t.Setenv("GOFLAGS", "-run=Never")
	root := t.TempDir()
	// The shell is a test fixture. The argument must reach it as literal text.
	const arg = "$(touch sentinel); echo *"
	r, err := Run(t.Context(), root, "/bin/sh", "-c", `printf '%s\n%s\n%s\n%s' "$1" "$HOME" "$SDLC_DUMMY_CREDENTIAL$GOFLAGS" "$GOPROXY $GOWORK $GOENV $GOTOOLCHAIN"`, "probe", arg)
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Split(r.Stdout, "\n")
	if len(fields) != 4 || fields[0] != arg || fields[2] != "" || fields[3] != "off off off local" {
		t.Fatalf("environment or argument leak: %q", fields)
	}
	if fields[1] == "" || fields[1] == os.Getenv("HOME") {
		t.Fatal("expected a private home")
	}
	if _, err := os.Stat(fields[1]); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("private home left behind: %v", err)
	}
}

func TestProcessGroup(t *testing.T) {
	// A child keeps the pipe open and would write the marker if only its
	// parent were stopped. Wait for it to start before cancelling.
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := Run(ctx, root, "/bin/sh", "-c", `(echo ready > ready; sleep 0.5; echo escaped > escaped) & wait`)
		done <- err
	}()
	for {
		if _, err := os.Stat(filepath.Join(root, "ready")); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("child did not start: %v", err)
		case <-time.After(5 * time.Millisecond):
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	time.Sleep(600 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(root, "escaped")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("child outlived cancellation: %v", err)
	}
}

func TestOutcomes(t *testing.T) {
	root := t.TempDir()
	r, err := Run(t.Context(), root, "/bin/sh", "-c", "echo failure >&2; exit 7")
	if err != nil || r.ExitCode == nil || *r.ExitCode != 7 || r.Stderr != "failure\n" {
		t.Fatalf("nonzero exit: %+v %v", r, err)
	}
	if _, err := Run(t.Context(), root, "/bin/sh", "-c", "kill -TERM $$"); err == nil {
		t.Error("signal reported as ordinary exit")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Run(ctx, root, "/bin/true"); !errors.Is(err, context.Canceled) {
		t.Errorf("precancelled: %v", err)
	}
	ctx, stop := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer stop()
	if _, err := Run(ctx, root, "/bin/sleep", "5"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("deadline: %v", err)
	}
}

func TestBoundedOutput(t *testing.T) {
	for _, n := range []int{outputLimit, outputLimit * 50} {
		script := fmt.Sprintf("head -c %d /dev/zero; head -c %d /dev/zero >&2", n, n)
		r, err := Run(t.Context(), t.TempDir(), "/bin/sh", "-c", script)
		if err != nil || r.ExitCode == nil || *r.ExitCode != 0 || len(r.Stdout) != outputLimit || len(r.Stderr) != outputLimit || r.Truncated != (n > outputLimit) {
			t.Fatalf("n=%d: stdout=%d stderr=%d truncated=%v err=%v", n, len(r.Stdout), len(r.Stderr), r.Truncated, err)
		}
	}
}
