//go:build darwin || linux

// Package runner executes trusted tools with bounded output. Process groups and
// environment filtering do not sandbox code running with the caller's identity.
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const outputLimit = 16 << 10

type capture struct {
	buf       bytes.Buffer
	truncated bool
	limit     int
}

// Always drain the pipe. A short write would change the child's behavior.
func (c *capture) Write(p []byte) (int, error) {
	n := min(len(p), c.limit-c.buf.Len())
	c.truncated = c.truncated || n < len(p)
	c.buf.Write(p[:n])
	return len(p), nil
}

type Result struct {
	ExitCode       *int
	Stdout, Stderr string
	Truncated      bool
}

// Start with a small allowlist. Reuse only operator-provided tool paths and
// caches. Dependencies must be vendored or present in the local module cache.
func environment(home string) []string {
	env := []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, "TMPDIR=" + home,
		"GOENV=off", "GOWORK=off", "GOTOOLCHAIN=local", "GOPROXY=off", "GOVCS=*:off",
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0",
	}
	cache := os.Getenv("GOCACHE")
	if cache == "" {
		if base, err := os.UserCacheDir(); err == nil {
			cache = filepath.Join(base, "go-build")
		}
	}
	if filepath.IsAbs(cache) {
		env = append(env, "GOCACHE="+cache)
	}
	modules := os.Getenv("GOMODCACHE")
	if modules == "" {
		paths := filepath.SplitList(os.Getenv("GOPATH"))
		if len(paths) > 0 {
			modules = filepath.Join(paths[0], "pkg", "mod")
		} else if user, err := os.UserHomeDir(); err == nil {
			modules = filepath.Join(user, "go", "pkg", "mod")
		}
	}
	if filepath.IsAbs(modules) {
		env = append(env, "GOMODCACHE="+modules)
	}
	return env
}

// Run returns ordinary nonzero exit codes as observations. Failure to execute,
// including signal death and failure to drain pipes, is a separate error.
func Run(ctx context.Context, dir, tool string, args ...string) (Result, error) {
	return RunWith(ctx, dir, tool, Options{}, args...)
}

type Options struct {
	gitAuth     string
	Archive     *os.File
	Input       string
	StdoutLimit int
	CodexHome   string
	WASI        bool
}

func RunWith(ctx context.Context, dir, tool string, opts Options, args ...string) (result Result, err error) {
	if opts.StdoutLimit == 0 {
		opts.StdoutLimit = outputLimit
	}
	if opts.StdoutLimit < 0 || opts.StdoutLimit > 4<<20 || len(opts.Input) > 128<<10 {
		return Result{}, errors.New("invalid command size limit")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	cmd := exec.CommandContext(ctx, tool, args...)
	if cmd.Err != nil {
		return Result{}, fmt.Errorf("%s unavailable: %w", tool, cmd.Err)
	}
	if !filepath.IsAbs(cmd.Path) {
		return Result{}, fmt.Errorf("%s must resolve to an absolute path", tool)
	}
	home, err := os.MkdirTemp("", "sdlc-run-")
	if err != nil {
		return Result{}, err
	}
	defer func() {
		if cleanup := os.RemoveAll(home); cleanup != nil {
			err = errors.Join(err, fmt.Errorf("clean temporary home: %w", cleanup))
		}
	}()
	// Go 1.27 can launch a detached telemetry process that recreates HOME
	// after cleanup. Seed the child's os.UserConfigDir before the first tool
	// starts. The parent process may use a different HOME or XDG_CONFIG_HOME.
	configDir := filepath.Join(home, ".config")
	if runtime.GOOS == "darwin" {
		configDir = filepath.Join(home, "Library", "Application Support")
	}
	telemetry := filepath.Join(configDir, "go", "telemetry")
	if err := os.MkdirAll(telemetry, 0700); err != nil {
		return Result{}, fmt.Errorf("prepare private Go settings: %w", err)
	}
	if err := os.WriteFile(filepath.Join(telemetry, "mode"), []byte("off\n"), 0600); err != nil {
		return Result{}, fmt.Errorf("disable private Go telemetry: %w", err)
	}
	stdout, stderr := capture{limit: opts.StdoutLimit}, capture{limit: outputLimit}
	cmd.Dir, cmd.Env = dir, environment(home)
	if opts.gitAuth != "" {
		cmd.Env = append(cmd.Env, "GIT_CONFIG_COUNT=2", "GIT_CONFIG_KEY_0=http.https://github.com/.extraheader", "GIT_CONFIG_VALUE_0="+opts.gitAuth, "GIT_CONFIG_KEY_1=http.followRedirects", "GIT_CONFIG_VALUE_1=false")
	}
	if opts.Archive != nil {
		if tool != "docker" || opts.Input != "" {
			return Result{}, errors.New("archive input requires Docker")
		}
		cmd.Stdin = opts.Archive
	}
	if opts.Input != "" {
		cmd.Stdin = strings.NewReader(opts.Input)
	}
	if opts.CodexHome != "" {
		if tool != "codex" || !filepath.IsAbs(opts.CodexHome) {
			return Result{}, errors.New("invalid Codex home")
		}
		cmd.Env = append(cmd.Env, "CODEX_HOME="+opts.CodexHome)
	}
	if tool == "go" {
		// Verification must work in a source snapshot without usable VCS
		// metadata. A single main package would otherwise write its binary
		// into the project, potentially replacing an existing executable.
		flags := "GOFLAGS=-buildvcs=false"
		if opts.WASI {
			cmd.Env = append(cmd.Env, "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
		} else if len(args) > 0 && args[0] == "build" {
			flags += " -o=" + os.DevNull
		}
		cmd.Env = append(cmd.Env, flags)
	}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	if err := cmd.Start(); err != nil {
		return Result{}, err
	}
	waitErr := cmd.Wait()
	// A tool may return while leaving children holding pipes or running in
	// the background. Clean up any survivors in this invocation's group.
	cleanup := cmd.Cancel()
	result = Result{Stdout: stdout.buf.String(), Stderr: stderr.buf.String(), Truncated: stdout.truncated || stderr.truncated}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	if cleanup != nil && !errors.Is(cleanup, os.ErrProcessDone) {
		return result, fmt.Errorf("clean process group: %w", cleanup)
	}
	var exit *exec.ExitError
	if waitErr != nil && (!errors.As(waitErr, &exit) || exit.ExitCode() < 0) {
		return result, waitErr
	}
	code := cmd.ProcessState.ExitCode()
	result.ExitCode = &code
	return result, nil
}
