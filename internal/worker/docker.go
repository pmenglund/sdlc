package worker

import (
	"context"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"time"

	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/runner"
	"github.com/pmenglund/sdlc/internal/verification"
	"github.com/pmenglund/sdlc/internal/workspace"
)

var imageID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")

// Validate requires a full local image identity. Never resolve a tag or pull.
func Validate(image string) error {
	if !imageID.MatchString(image) {
		return errors.New("supply the approved local worker image ID (sha256 and 64 lowercase hex digits)")
	}
	return nil
}

func arguments(image, name string) []string {
	return []string{"run", "--rm", "--interactive", "--name", name, "--pull=never", "--network=none", "--read-only", "--user=65532:65532",
		"--security-opt=no-new-privileges", "--cap-drop=ALL", "--pids-limit=256", "--cpus=2", "--memory=2g", "--memory-swap=2g",
		"--tmpfs=/tmp:rw,exec,nosuid,nodev,size=1536m,mode=1777", "--entrypoint=/sdlc-worker", image}
}

// Verify sends only the selected source tree. Docker, credentials and cache
// paths stay outside the worker. There is no fallback to native execution.
func Verify(ctx context.Context, dir, image string, policy config.Config) ([]verification.Result, verification.Status, error) {
	if err := Validate(image); err != nil {
		return nil, verification.Error, err
	}
	if err := policy.Validate(); err != nil {
		return nil, verification.Error, err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute+time.Duration(len(policy.Required)*policy.TimeoutSeconds)*time.Second)
	defer cancel()
	digest, err := workspace.Digest(ctx, dir, byteLimit)
	if err != nil {
		return nil, verification.Error, err
	}
	archive, err := os.CreateTemp("", "sdlc-job-*")
	if err != nil {
		return nil, verification.Error, err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	if err := pack(ctx, dir, archive); err != nil {
		return nil, verification.Error, err
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return nil, verification.Error, err
	}
	var id [16]byte
	rand.Read(id[:])
	name := fmt.Sprintf("sdlc-%x", id)
	result, err := runner.RunWith(ctx, dir, "docker", runner.Options{Archive: archive, StdoutLimit: 64 << 10}, arguments(image, name)...)
	if err != nil {
		// Process group cancellation stops the client. The daemon is separate.
		clean, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		_, _ = runner.Run(clean, dir, "docker", "rm", "--force", name)
		if ctx.Err() != nil {
			return nil, verification.Error, ctx.Err()
		}
		return nil, verification.Error, errors.New("cannot run Docker, check the local runtime and approved image")
	}
	if result.Truncated || result.ExitCode == nil || *result.ExitCode != 0 {
		return nil, verification.Error, errors.New("offline worker failed, check the local image ID, runtime limits and worker toolchain")
	}
	return decode(result.Stdout, digest, policy.Required)
}

func decode(raw, digest string, names []string) ([]verification.Result, verification.Status, error) {
	var r receipt
	invalid := errors.New("worker returned an invalid or incomplete result")
	if json.Unmarshal([]byte(raw), &r, json.RejectUnknownMembers(true)) != nil || r.Source != digest || len(r.Checks) != len(names) {
		return nil, verification.Error, invalid
	}
	expected, err := verification.GoChecks(names)
	if err != nil {
		return nil, verification.Error, invalid
	}
	status := verification.Passed
	for i, c := range r.Checks {
		if c.Name != expected[i].Name() || c.DurationMS < 0 || c.Detail != "" {
			return nil, verification.Error, invalid
		}
		if status != verification.Passed {
			if c.Status != verification.Skipped || c.ExitCode != nil || len(c.Argv) > 0 {
				return nil, verification.Error, invalid
			}
			continue
		}
		if !slices.Equal(c.Argv, verification.Arguments(expected[i])) {
			return nil, verification.Error, invalid
		}
		switch c.Status {
		case verification.Passed:
			if c.ExitCode == nil || *c.ExitCode != 0 {
				return nil, verification.Error, invalid
			}
		case verification.Failed:
			if c.ExitCode == nil || *c.ExitCode < 0 || (*c.ExitCode == 0 && c.Name != "formatting") {
				return nil, verification.Error, invalid
			}
			status = c.Status
			r.Checks[i].Detail = "worker check failed"
		case verification.Error, verification.Cancelled:
			return nil, verification.Error, errors.New("worker check unavailable, inspect the isolated toolchain and timeout")
		default:
			return nil, verification.Error, invalid
		}
	}
	return r.Checks, status, nil
}
