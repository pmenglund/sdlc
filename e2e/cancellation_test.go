//go:build darwin || linux

package e2e_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A lock held by the actual test executable distinguishes cleanup of the
// entire process group from merely terminating the parent "go test" command.
const hangingTest = `package main

import (
	"os"
	"syscall"
	"testing"
	"time"
)

func TestHang(t *testing.T) {
	f, err := os.Create("running.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("ready"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Second)
	t.Fatal("verification did not stop the hanging test")
}
`

func TestProcessCleanup(t *testing.T) {
	for _, scenario := range []string{"timeout", "interrupt"} {
		t.Run(scenario, func(t *testing.T) {
			p := healthyProject(t)
			p.write(t, "hang_test.go", hangingTest)
			marker := filepath.Join(p.root, "running.lock")
			start := time.Now()
			var r report
			if scenario == "timeout" {
				p.write(t, policyPath, `{"version":1,"required":["formatting","build","vet","unit"],"timeout_seconds":3}`)
				r = p.run(t, 3, "error", "verify")
				r.assertChecks(t, coreChecks(), "unit")
				if r.TimeoutSeconds != 3 || time.Since(start) < 3*time.Second || !strings.Contains(r.Checks[3].Detail, "timeout") {
					t.Fatalf("expected unit deadline, got %+v", r)
				}
			} else {
				r = p.invoke(t, func(proc *os.Process) error {
					deadline := time.Now().Add(12 * time.Second)
					for time.Now().Before(deadline) {
						if b, err := os.ReadFile(marker); err == nil && string(b) == "ready" {
							return proc.Signal(os.Interrupt)
						}
						time.Sleep(10 * time.Millisecond)
					}
					return errors.New("test did not reach the lock before interrupt")
				}, 130, "cancelled", "verify")
				r.assertChecks(t, coreChecks(), "unit")
			}
			if elapsed := time.Since(start); elapsed > 15*time.Second {
				t.Fatalf("verification took %s to stop", elapsed)
			}
			if p.read(t, "running.lock") != "ready" {
				t.Fatal("hanging test never ran")
			}
			requireUnlocked(t, marker)
		})
	}
}

func requireUnlocked(t *testing.T, marker string) {
	t.Helper()
	f, err := os.Open(marker)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	deadline := time.Now().Add(time.Second)
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("test subprocess still holds the lock after sdlc exited")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
