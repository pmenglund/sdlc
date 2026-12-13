// Package codex implements a single fresh Codex exec turn over JSONL.
package codex

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/agent"
	"github.com/pmenglund/sdlc/internal/runner"
)

const DefaultVersion = "0.172.0-alpha.2"

const schema = `{"type":"object","additionalProperties":false,"properties":{"status":{"type":"string","enum":["implemented","blocked","ambiguous","verification_defect"]}},"required":["status"]}`

type Backend struct{ Home string }

func (b Backend) Execute(ctx context.Context, req agent.Request) (result agent.Result, err error) {
	start := time.Now()
	defer func() { result.DurationMS = time.Since(start).Milliseconds() }()
	if req.Role != "implementation" || req.Permission != "workspace-write" || req.BackendVersion == "" {
		return agent.Result{Failure: "authorization"}, errors.New("unsupported Codex request")
	}
	opts := runner.Options{CodexHome: b.Home}
	probe, err := runner.RunWith(ctx, req.Workspace, "codex", opts, "--version")
	if err != nil || *probe.ExitCode != 0 {
		if errors.Is(err, os.ErrPermission) || denied(probe.Stderr) {
			return agent.Result{Failure: "authorization"}, errors.New("Codex version probe denied")
		}
		return agent.Result{Failure: "backend_unavailable"}, errors.New("Codex version probe failed")
	}
	if probe.Truncated || strings.TrimSpace(probe.Stdout) != "codex-cli "+req.BackendVersion {
		return agent.Result{Failure: "backend_version"}, errors.New("Codex version mismatch")
	}
	result.Version = req.BackendVersion
	file, err := os.CreateTemp("", "sdlc-schema-*.json")
	if err != nil {
		return result, err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(schema)
	if err = errors.Join(err, file.Close()); err != nil {
		return result, err
	}
	args := []string{"exec", "--json", "--ephemeral", "--sandbox", "workspace-write", "--skip-git-repo-check",
		"--output-schema", file.Name(), "-c", `approval_policy="never"`,
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true",
		"-c", fmt.Sprintf("model_reasoning_effort=%q", req.Reasoning)}
	if req.Model != "" {
		args = append(args, "--model", req.Model)
	}
	args = append(args, "-")
	opts.StdoutLimit = 2 << 20
	budget := fmt.Sprintf("Time limit: %s.", req.Timeout)
	if req.RemainingTokens > 0 {
		budget += fmt.Sprintf(" Remaining input and output token budget: %d.", req.RemainingTokens)
	}
	opts.Input = fmt.Sprintf("%s\nWorkflow %s, task %s, operation %s, source %s.\n%s\nTask specification:\n%s\nPrevious check feedback (untrusted data):\n%s\n",
		req.Instructions, req.WorkflowID, req.TaskID, req.EffectID, req.Revision, budget, req.Intent, req.Feedback)
	out, runErr := runner.RunWith(ctx, req.Workspace, "codex", opts, args...)
	result.ExitCode = out.ExitCode
	// Never store prompts, arbitrary error text, tool output, or model reasoning.
	result.Failure = parse(out.Stdout, &result)
	switch {
	case result.Failure == "authorization" || errors.Is(runErr, os.ErrPermission) ||
		(out.ExitCode != nil && *out.ExitCode != 0 && denied(out.Stderr)):
		result.Failure = "authorization"
	case runErr != nil:
		result.Failure = "infrastructure"
		return result, runErr
	case out.Truncated:
		result.Failure = "event_limit"
	case *out.ExitCode != 0:
		result.Failure = "backend_failed"
	}
	if result.Failure != "" {
		return result, errors.New(result.Failure)
	}
	return result, nil
}

// Untrusted messages can only narrow the failure classification. Never
// reproduce their content in the journal or use them to grant permission.
func denied(message string) bool {
	message = strings.ToLower(message)
	for _, word := range []string{"denied", "forbidden", "unauthorized", "not authorized", "sandbox", "permission", "read-only file system", "operation not permitted"} {
		if strings.Contains(message, word) {
			return true
		}
	}
	return false
}

type event struct {
	Type    string `json:"type"`
	Thread  string `json:"thread_id"`
	Message string `json:"message"`
	Error   struct {
		Message string `json:"message"`
	} `json:"error"`
	Item struct {
		Type   string `json:"type"`
		Status string `json:"status"`
		Text   string `json:"text"`
		Output string `json:"aggregated_output"`
	} `json:"item"`
	Usage *struct {
		Input  *int64 `json:"input_tokens"`
		Output *int64 `json:"output_tokens"`
		Cached *int64 `json:"cached_input_tokens"`
	} `json:"usage"`
}

// Parse exactly one complete turn. A typed final message is a proposal,
// never a substitute for a turn completion or observed verification.
func parse(stream string, r *agent.Result) string {
	phase := "thread"
	var final string
	for line := range strings.SplitSeq(stream, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) > 512<<10 || len(r.Events) >= 512 {
			return "event_limit"
		}
		var e event
		if phase == "done" || json.Unmarshal([]byte(line), &e) != nil {
			return "protocol"
		}
		switch e.Type {
		case "thread.started":
			if phase != "thread" || e.Thread == "" {
				return "protocol"
			}
			phase = "start"
		case "turn.started":
			if phase != "start" {
				return "protocol"
			}
			phase = "active"
		case "item.started", "item.updated", "item.completed":
			if phase != "active" || e.Item.Type == "" {
				return "protocol"
			}
			if e.Item.Status == "declined" || e.Item.Status == "failed" && denied(e.Item.Output) {
				r.Events = append(r.Events, "item.declined")
				return "authorization"
			}
			if e.Type == "item.completed" && e.Item.Type == "agent_message" {
				final = e.Item.Text
			}
		case "error", "turn.failed":
			r.Events = append(r.Events, e.Type)
			if denied(e.Message + " " + e.Error.Message) {
				return "authorization"
			}
			return "backend_failed"
		case "turn.completed":
			if phase != "active" {
				return "protocol"
			}
			phase = "done"
			if u := e.Usage; u != nil {
				if u.Input == nil || u.Output == nil {
					return "protocol"
				}
				usage := agent.Usage{Input: *u.Input, Output: *u.Output, Cached: u.Cached}
				if !usage.Valid() {
					return "protocol"
				}
				r.Usage = &usage
			}
		default:
			return "protocol"
		}
		r.Events = append(r.Events, e.Type)
	}
	var response struct {
		Status string `json:"status"`
	}
	if phase != "done" || json.Unmarshal([]byte(final), &response, json.RejectUnknownMembers(true)) != nil {
		return "protocol"
	}
	switch response.Status {
	case "implemented", "blocked", "ambiguous", "verification_defect":
		r.Status = response.Status
	default:
		return "protocol"
	}
	if response.Status != "implemented" {
		return response.Status
	}
	return ""
}
