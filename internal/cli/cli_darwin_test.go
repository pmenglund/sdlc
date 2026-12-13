package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestMacOSCommands(t *testing.T) {
	var help bytes.Buffer
	if code := Run(t.Context(), []string{"--help"}, &help, &help); code != ok || !strings.Contains(help.String(), "verify") {
		t.Fatalf("expected local validation help, got %d %q", code, help.String())
	}
	for _, command := range []string{"worker", "plan", "export", "check", "accept", "pr-open"} {
		if strings.Contains(help.String(), "  "+command+" ") {
			t.Errorf("advertised Linux command %s", command)
		}
		var out, diag bytes.Buffer
		code := Run(t.Context(), []string{command, "--format=json"}, &out, &diag)
		var result report
		if err := json.Unmarshal(out.Bytes(), &result); err != nil || code != invalid || result.Status != "error" ||
			result.Command != command || !strings.Contains(result.Message, "requires Linux") {
			t.Errorf("%s: exit %d, output %s, diagnostics %s", command, code, out.String(), diag.String())
		}
	}
}
