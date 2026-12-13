// Package agent describes a single, bounded implementation turn.
// The workflow owns verification and never accepts a verdict from this port.
package agent

import (
	"context"
	"time"
)

type Agent interface {
	Execute(context.Context, Request) (Result, error)
}

type Request struct {
	WorkflowID, TaskID, EffectID                 string
	Role, Instructions, Intent, Feedback         string
	Workspace, Revision                          string
	Model, Reasoning, Permission, BackendVersion string
	Timeout                                      time.Duration
	RemainingTokens                              int64 // zero when the operator did not set a token cap
}

type Usage struct {
	Input  int64  `json:"input_tokens"`
	Output int64  `json:"output_tokens"`
	Cached *int64 `json:"cached_input_tokens,omitempty"`
}

func (u Usage) Valid() bool {
	return u.Input >= 0 && u.Output >= 0 && u.Input <= 1e12 && u.Output <= 1e12 &&
		(u.Cached == nil || (*u.Cached >= 0 && *u.Cached <= u.Input))
}

type Result struct {
	Model      string `json:"requested_model,omitempty"`
	Reasoning  string `json:"reasoning,omitempty"`
	Status     string `json:"status"`
	Failure    string `json:"failure,omitempty"`
	Version    string `json:"backend_version,omitempty"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	DurationMS int64  `json:"duration_ms"`
	Usage      *Usage `json:"usage,omitempty"`
	// Retain normalized event kinds only. Event bodies can contain private data.
	Events []string `json:"events,omitempty"`
}
