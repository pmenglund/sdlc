package cli

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"strings"
	"testing"
)

func TestSkillsSetupRetry(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Symlink(t.TempDir(), ".agents"); err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	if code := Run(t.Context(), []string{"init", "--skills"}, io.Discard, &diag); code != invalid || !strings.Contains(diag.String(), "sdlc skills install") {
		t.Fatalf("expected setup recovery instructions, got %d %q", code, diag.String())
	}
	if err := os.Remove(".agents"); err != nil {
		t.Fatal(err)
	}
	if code := Run(t.Context(), []string{"init", "--skills"}, io.Discard, io.Discard); code != invalid {
		t.Fatalf("init did not preserve policy conflict: %d", code)
	}
	if _, err := os.Lstat(".agents"); !os.IsNotExist(err) {
		t.Fatalf("policy conflict installed skills: %v", err)
	}
	var out bytes.Buffer
	if code := Run(t.Context(), []string{"skills", "install"}, &out, io.Discard); code != ok || !strings.Contains(out.String(), ".agents/skills") {
		t.Fatalf("retry failed: %d %q", code, out.String())
	}
}

func TestSkillConsent(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  bool
	}{
		{" YES \n", true}, {"y", false}, {"\n", false}, {"yesterday\n", false},
		{strings.Repeat(" ", 65) + "y\n", false},
	} {
		if got := confirm(bufio.NewReaderSize(strings.NewReader(tc.input), 64), io.Discard, "Install?"); got != tc.want {
			t.Errorf("input %q: got %v", tc.input, got)
		}
	}
}
