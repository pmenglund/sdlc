package verification

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeCheck struct {
	name   string
	result Result
	err    error
	calls  int
}

func (f *fakeCheck) Name() string { return f.name }
func (f *fakeCheck) Run(context.Context, string) (Result, error) {
	f.calls++
	return f.result, f.err
}

func TestSummary(t *testing.T) {
	checks := []Check{&fakeCheck{name: "a"}, &fakeCheck{name: "b"}}
	a := Result{Name: "a", Status: Passed, ExitCode: new(0)}
	b := Result{Name: "b", Status: Passed, ExitCode: new(0)}
	if summary(checks, []Result{a, b}) != Passed {
		t.Fatal("complete results rejected")
	}
	if summary(nil, nil) != Error {
		t.Error("empty plan passed")
	}
	for _, results := range [][]Result{
		nil, {a}, {b, a}, {a, a}, {a, b, b}, {a, {Name: "b", Status: Skipped}},
		{a, {Name: "b", Status: Passed}}, {a, {Name: "b", Status: Passed, ExitCode: new(1)}},
		{a, {Name: "b", Status: "unknown"}},
	} {
		if summary(checks, results) != Error {
			t.Errorf("bad results: %+v", results)
		}
	}
}

func TestFailClosed(t *testing.T) {
	for _, tc := range []struct {
		status Status
		err    error
		want   Status
	}{
		{Passed, errors.New("transport"), Error},
		{Passed, context.Canceled, Cancelled},
		{Failed, nil, Failed},
		{Skipped, nil, Error},
		{"", nil, Error},
	} {
		first := &fakeCheck{name: "first", result: Result{Status: tc.status, ExitCode: new(0)}, err: tc.err}
		next := &fakeCheck{name: "next"}
		results, status := Run(t.Context(), ".", time.Second, []Check{first, next})
		if status != tc.want || results[1].Status != Skipped || next.calls != 0 {
			t.Errorf("status=%s results=%+v calls=%d", status, results, next.calls)
		}
	}
}

func TestRace(t *testing.T) {
	if _, err := GoChecks([]string{"arbitrary"}); err == nil {
		t.Fatal("unknown check")
	}
	checks, err := GoChecks([]string{"race"})
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	const script = "#!/bin/sh\n[ \"$*\" = 'test -race -count=1 ./...' ] || exit 2\nexit 1\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	results, status := Run(t.Context(), ".", time.Second, checks)
	if status != Failed || *results[0].ExitCode != 1 {
		t.Fatalf("race failure not propagated: %+v", results)
	}
}
