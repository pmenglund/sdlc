package proof

import (
	"context"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/runner"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

type guest struct {
	runtime wazero.Runtime
	code    wazero.CompiledModule
	hash    string
}

func (g *guest) close() { _ = g.runtime.Close(context.Background()) }

// Reject filesystem replacements before loading dependency source. Native
// compilation still belongs in a disposable worker with no privileged mounts.
func Module(ctx context.Context, dir string) (string, error) {
	out, err := runner.Run(ctx, dir, "go", "mod", "edit", "-json")
	var mod struct {
		Module  struct{ Path string }
		Replace []any
	}
	if err != nil || out.Truncated || *out.ExitCode != 0 || json.Unmarshal([]byte(out.Stdout), &mod) != nil || mod.Module.Path == "" || len(mod.Replace) > 0 {
		return "", errors.New("module inspection failed or unsupported replace directive")
	}
	return mod.Module.Path, nil
}

func buildGuest(ctx context.Context, dir string) (*guest, error) {
	return compile(ctx, dir, false)
}

// IsolatedTests runs the root package's test binary as a second untrusted
// WASI guest. Its own PASS output cannot satisfy independent requirements.
func IsolatedTests(ctx context.Context, dir string) (string, error) {
	g, err := compile(ctx, dir, true)
	if err != nil {
		return "", err
	}
	defer g.close()
	out, err := g.run(ctx, []string{"-test.v", "-test.count=1"})
	if err != nil {
		return "", err
	}
	if !strings.Contains(out, "--- PASS: ") || strings.Contains(out, "--- SKIP: ") || !strings.HasSuffix(out, "PASS\n") {
		return "", errors.New("no passing root tests or skipped WASI test")
	}
	return g.hash, nil
}

func compile(ctx context.Context, dir string, tests bool) (*guest, error) {
	if _, err := Module(ctx, dir); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "sdlc-wasi-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	file := filepath.Join(tmp, "app.wasm")
	args := []string{"build", "-mod=readonly", "-trimpath", "-o", file, "."}
	if tests {
		args = append([]string{"test", "-c"}, args[1:]...)
	}
	out, err := runner.RunWith(ctx, dir, "go", runner.Options{WASI: true}, args...)
	if err != nil || *out.ExitCode != 0 {
		return nil, errors.New("WASI build failed, no behavioral observation")
	}
	info, err := os.Stat(file)
	if err != nil || info.Size() > 32<<20 {
		return nil, errors.New("missing or oversized WASI executable")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().WithMemoryLimitPages(2048).WithCloseOnContextDone(true))
	g := &guest{runtime: runtime, hash: artifact.Digest(b)}
	if _, err = wasi_snapshot_preview1.Instantiate(ctx, runtime); err == nil {
		g.code, err = runtime.CompileModule(ctx, b)
	}
	if err != nil {
		g.close()
		return nil, errors.New("cannot compile WASI guest")
	}
	return g, nil
}

type output struct {
	buf      strings.Builder
	overflow bool
}

func (o *output) Write(p []byte) (int, error) {
	if len(p) > 16384-o.buf.Len() {
		o.overflow = true
		return len(p), nil
	}
	return o.buf.Write(p)
}

func (g *guest) run(ctx context.Context, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var stdout output
	// Fresh memory each case. No preopened directories, network or inherited env.
	settings := wazero.NewModuleConfig().WithName("").WithArgs(append([]string{"application"}, args...)...).WithStdout(&stdout)
	instance, err := g.runtime.InstantiateModule(ctx, g.code, settings)
	if instance != nil {
		defer instance.Close(context.Background())
	}
	if err != nil || ctx.Err() != nil || stdout.overflow {
		return "", errors.New("guest failed, timed out or exceeded 16 KiB stdout")
	}
	return stdout.buf.String(), nil
}
