//go:build race && (darwin || linux)

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/verification"
)

// Exercise the actual Go detector in a disposable module. A missing compiler
// or broken fixture cannot satisfy the expected behavioral failure.
func TestRaceDetector(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/racy")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	if err := os.Mkdir(".sdlc", 0700); err != nil {
		t.Fatal(err)
	}
	const policy = `{"version":1,"required":["formatting","build","vet","unit","race"],"timeout_seconds":120}`
	if err := os.WriteFile(config.Path, []byte(policy), 0600); err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	code := Run(t.Context(), []string{"verify", "--format=json"}, &out, &diag)
	var result report
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if code != violation || len(result.Checks) != 5 || result.Checks[4].Name != "race" || result.Checks[4].Status != verification.Failed || !strings.Contains(diag.String(), "WARNING: DATA RACE") {
		t.Fatalf("expected race detection after passing ordinary checks, exit %d\n%s\n%s", code, out.String(), diag.String())
	}
}
