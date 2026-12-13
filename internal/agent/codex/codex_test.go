package codex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pmenglund/sdlc/internal/agent"
)

const stream = `{"type":"thread.started","thread_id":"opaque"}
{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"{\"status\":\"implemented\"}"}}
{"type":"turn.completed","usage":{"input_tokens":8,"output_tokens":3,"cached_input_tokens":2}}`

func TestProtocol(t *testing.T) {
	var r agent.Result
	if reason := parse(stream, &r); reason != "" || r.Status != "implemented" || r.Usage.Input != 8 || *r.Usage.Cached != 2 || len(r.Events) != 4 {
		t.Fatalf("%s: %+v", reason, r)
	}
	for _, tc := range []struct{ input, want string }{
		{"", "protocol"},
		{"garbage", "protocol"},
		{stream + "\n" + stream, "protocol"},
		{stream[:strings.LastIndex(stream, "\n")], "protocol"},
		{strings.Replace(stream, "implemented", "accepted", 1), "protocol"},
		{strings.Replace(stream, "implemented", "ambiguous", 1), "ambiguous"},
		{strings.Replace(stream, "implemented", "verification_defect", 1), "verification_defect"},
		{strings.Replace(stream, `"input_tokens":8`, `"input_tokens":-1`, 1), "protocol"},
		{strings.Replace(stream, `"cached_input_tokens":2`, `"cached_input_tokens":99`, 1), "protocol"},
		{strings.Replace(stream, `"input_tokens":8`, `"input_tokens":8,"input_tokens":9`, 1), "protocol"},
		{strings.Replace(stream, `"type":"agent_message"`, `"type":"command_execution","status":"declined"`, 1), "authorization"},
		{`{"type":"turn.failed","error":{"message":"permission denied"}}`, "authorization"},
		{`{"type":"error","message":"disconnected"}`, "backend_failed"},
		{strings.Repeat("a", 1<<20), "event_limit"},
	} {
		var result agent.Result
		if got := parse(tc.input, &result); got != tc.want {
			t.Errorf("input %.80q: %q want %q", tc.input, got, tc.want)
		}
	}
}

func TestUnknownUsage(t *testing.T) {
	raw := stream[:strings.LastIndex(stream, `,"usage"`)] + "}"
	var r agent.Result
	if parse(raw, &r) != "" || r.Usage != nil {
		t.Fatalf("%+v", r)
	}
}

func TestBackend(t *testing.T) {
	tools, root, home := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("PATH", tools)
	t.Setenv("OPENAI_API_KEY", "dummy")
	req := agent.Request{Workspace: root, Role: "implementation", Permission: "workspace-write", BackendVersion: DefaultVersion, Model: "test-model", Reasoning: "medium", Intent: "a literal $(touch unsafe)", RemainingTokens: 100}
	b := Backend{Home: home}
	got, err := b.Execute(t.Context(), req)
	if err == nil || got.Failure != "backend_unavailable" {
		t.Fatalf("missing tool: %+v %v", got, err)
	}
	for _, tc := range []struct{ version, body, failure string }{
		{"other", "exit 1", "backend_version"},
		{DefaultVersion, "echo 'Read-only file system: sensitive-text' >&2; exit 1", "authorization"},
		{DefaultVersion, "echo '{}'", "protocol"},
		{DefaultVersion, "echo 'sensitive-text' >&2; exit 7", "backend_failed"},
		{DefaultVersion, "/bin/cat <<'JSON'\n" + stream + "\nJSON", ""},
	} {
		script := `#!/bin/sh
set -eu
if [ "$1" = --version ]; then echo "codex-cli ` + tc.version + `"; exit 0; fi
[ "$CODEX_HOME" = '` + home + `' ]
[ -z "${OPENAI_API_KEY:-}" ]
case "$*" in *'--output-schema '*'approval_policy="never"'*'--model test-model -') ;; *) exit 20;; esac
prompt=$(/bin/cat)
case "$prompt" in *'token budget: 100.'*'a literal $(touch unsafe)'*) ;; *) exit 21;; esac
` + tc.body + "\n"
		if err := os.WriteFile(filepath.Join(tools, "codex"), []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		got, err := b.Execute(t.Context(), req)
		if (err == nil) != (tc.failure == "") || got.Failure != tc.failure || strings.Contains(fmt.Sprint(got, err), "sensitive-text") {
			t.Fatalf("want %q: %+v %v", tc.failure, got, err)
		}
	}
}
