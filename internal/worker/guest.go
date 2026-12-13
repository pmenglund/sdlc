package worker

import (
	"context"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"time"

	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/workspace"
)

type receipt struct {
	Source string                `json:"source"`
	Checks []verification.Result `json:"checks"`
}

// Serve handles a single job inside the disposable image.
func Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	if os.Geteuid() != 65532 {
		return errors.New("worker requires its unprivileged image user")
	}
	dir, err := os.MkdirTemp("", "source-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := unpack(ctx, dir, in); err != nil {
		return err
	}
	policy, err := config.Load(dir)
	if err != nil {
		return err
	}
	checks, err := verification.GoChecks(policy.Required)
	if err != nil {
		return err
	}
	before, err := workspace.Digest(ctx, dir, byteLimit)
	if err != nil {
		return err
	}
	results, _ := verification.Run(ctx, dir, time.Duration(policy.TimeoutSeconds)*time.Second, checks)
	after, err := workspace.Digest(ctx, dir, byteLimit)
	if err != nil || before != after {
		return errors.New("worker inputs changed")
	}
	for i := range results {
		// Diagnostics may contain arbitrary source, file names, or tool output.
		results[i].Detail = ""
	}
	return json.MarshalWrite(out, receipt{before, results})
}
