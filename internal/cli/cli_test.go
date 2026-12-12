package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestCommandLine(t *testing.T) {
	for _, tc := range []struct {
		args string
		want int
	}{
		{"", invalid}, {"--help", ok}, {"verify -h", ok}, {"run", invalid}, {"init --ci", invalid},
		{"doctor --bad", invalid}, {"version extra", invalid}, {"verify --ci --format=text", invalid},
	} {
		if got := Run(t.Context(), strings.Fields(tc.args), io.Discard, io.Discard); got != tc.want {
			t.Errorf("%s: got %d", tc.args, got)
		}
	}
	if code := Run(t.Context(), []string{"version"}, brokenWriter{}, io.Discard); code != execution {
		t.Fatalf("writer error returned %d", code)
	}
}

func TestDiagnosticSeparation(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	if code := Run(t.Context(), []string{"init"}, io.Discard, io.Discard); code != ok {
		t.Fatal("init")
	}
	if err := os.WriteFile("go.mod", []byte("module example.org/test\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "gofmt"), []byte("#!/bin/sh\necho 'untrusted-output'\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	for _, mode := range []string{"--ci", "--format=json"} {
		var out, diag bytes.Buffer
		code := Run(t.Context(), []string{"verify", mode}, &out, &diag)
		if code != violation || !json.Valid(out.Bytes()) || strings.Contains(out.String(), "untrusted-output") {
			t.Errorf("bad report %s", out.String())
		}
		if !strings.Contains(diag.String(), "formatting") || strings.Contains(diag.String(), "untrusted-output") != (mode != "--ci") {
			t.Errorf("unexpected diagnostics %s", diag.String())
		}
	}
}
