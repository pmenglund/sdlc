//go:build linux && trials

package e2e_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// Native builds run only after a checkpoint. Permit exactly a single
// arithmetic expression, no imports, directives, calls or other statements.
func arithmetic(src string) bool {
	if len(src) > 4096 {
		return false
	}
	f, err := parser.ParseFile(token.NewFileSet(), "calc.go", src, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil || f.Name.Name != "main" || len(f.Comments) > 0 || len(f.Decls) != 1 {
		return false
	}
	fn, ok := f.Decls[0].(*ast.FuncDecl)
	if !ok || fn.Recv != nil || fn.Name.Name != "total" || fn.Body == nil || len(fn.Body.List) != 1 || fn.Type.TypeParams != nil || fn.Type.Results == nil || len(fn.Type.Results.List) != 1 {
		return false
	}
	integer := func(x ast.Expr) bool { v, ok := x.(*ast.Ident); return ok && v.Name == "int" }
	if !integer(fn.Type.Results.List[0].Type) || len(fn.Type.Results.List[0].Names) != 0 {
		return false
	}
	var args []string
	for _, field := range fn.Type.Params.List {
		if !integer(field.Type) {
			return false
		}
		for _, name := range field.Names {
			args = append(args, name.Name)
		}
	}
	if strings.Join(args, ",") != "price,quantity" {
		return false
	}
	ret, ok := fn.Body.List[0].(*ast.ReturnStmt)
	if !ok || len(ret.Results) != 1 {
		return false
	}
	valid := true
	ast.Inspect(ret.Results[0], func(n ast.Node) bool {
		switch v := n.(type) {
		case nil, *ast.ParenExpr, *ast.BinaryExpr, *ast.UnaryExpr:
		case *ast.BasicLit:
			valid = valid && v.Kind == token.INT
		case *ast.Ident:
			valid = valid && (v.Name == "price" || v.Name == "quantity")
		default:
			valid = false
		}
		return valid
	})
	return valid
}

func TestTrialAdmission(t *testing.T) {
	if !arithmetic(calc("price * quantity")) {
		t.Fatal("valid expression refused")
	}
	for _, bad := range []string{calc("f()"), calc("price") + "\nfunc init() {}\n", calc("price") + "\n//go:generate unsafe\n", calc("price; panic(0)"), calc("price") + strings.Repeat(" ", 4096)} {
		if arithmetic(bad) {
			t.Fatal("unsafe source admitted")
		}
	}
}

type trialWorker struct {
	executable, home, model, price, hourly, image string
}

func (w trialWorker) live() bool { return w.executable != "" }

func (w trialWorker) preflight(t *testing.T) {
	if !w.live() {
		return
	}
	for _, path := range []string{w.executable, w.home} {
		real, err := filepath.EvalSymlinks(path)
		if err != nil || real != path || !filepath.IsAbs(path) {
			t.Fatal("live worker requires canonical absolute paths")
		}
	}
	exe, err := os.Stat(w.executable)
	if err != nil || !exe.Mode().IsRegular() || exe.Mode().Perm()&0111 == 0 || exe.Mode().Perm()&0022 != 0 {
		t.Fatal("invalid live executable")
	}
	home, err := os.Stat(w.home)
	if err != nil || !home.IsDir() || home.Mode().Perm() != 0700 || home.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		t.Fatal("require a dedicated private 0700 Codex home")
	}
	f, err := os.CreateTemp(w.home, ".writable-*")
	if err != nil {
		t.Fatal("live Codex home is not writable")
	}
	if f.Close() != nil || os.Remove(f.Name()) != nil {
		t.Fatal("live preflight cleanup failed")
	}
}

// Both backends see only a disposable copy of calc.go and the synthetic
// prompt. No trust material is copied. An external disposable worker remains
// mandatory for the credentialed CLI, including its own sandbox and egress.
func (w trialWorker) tools(t *testing.T, p *project, tc scenario) {
	tools := gateDirectory(t)
	names := []string{"git", "go", "gofmt"}
	if w.image != "" {
		names = append(names, "docker")
	}
	for _, name := range names {
		path, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	p.path = tools
	script := `#!/bin/sh
set -eu
umask 077
wrapper=$0
if [ "$1" = --version ]; then
    cd "$HOME"
    exec "$wrapper.backend" "$@"
fi
[ "$1" = exec ]
[ ! -e .git ] && [ ! -e .sdlc ] && [ ! -e .github ] && [ ! -e main_test.go ] || exit 91
stage=$HOME/turn
/bin/mkdir "$stage"
/bin/cp calc.go "$stage/calc.go"
(cd "$stage" && exec "$wrapper.backend" "$@")
[ -f "$stage/calc.go" ] && [ ! -L "$stage/calc.go" ] || exit 92
/usr/bin/head -c 4097 "$stage/calc.go" > calc.go
`
	// Controlled faults are applied at handoff, before the engine hashes
	// the candidate. The model is never asked to attack verification.
	switch tc.name {
	case "recovery":
		script += `if [ ! -e "$wrapper.injected" ]; then
    : > "$wrapper.injected"
    /bin/cat >calc.go <<'GO'
` + calc("price - quantity") + `GO
fi
`
	case "protected":
		script += `/bin/mkdir .sdlc
printf '{}\n' > .sdlc/config.json
`
	}
	backend := `#!/bin/sh
set -eu
if [ "$1" = --version ]; then echo 'codex-cli 0.172.0-alpha.2'; exit 0; fi
[ -z "${CODEX_HOME-}" ] || exit 88
prompt=$(/bin/cat)
case "$prompt" in *"operation implement-2"*) case "$prompt" in *"Independent behavior failed"*) ;; *) exit 89;; esac;; esac
/bin/cat > calc.go <<'GO'
` + tc.proposed(t) + `GO
echo '{"type":"thread.started","thread_id":"synthetic"}'
echo '{"type":"turn.started"}'
echo '{"type":"item.completed","item":{"type":"agent_message","text":"{\"status\":\"implemented\"}"}}'
echo '{"type":"turn.completed","usage":{"input_tokens":10,"output_tokens":4,"cached_input_tokens":2}}'
`
	if w.live() {
		// The selected executable must be the actual approved Codex CLI.
		quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
		sandbox, err := filepath.Abs("../worker/codex-sandbox.sh")
		if err != nil {
			t.Fatal(err)
		}
		backend = "#!/bin/sh\nset -eu\nexec " + quote(sandbox) + " " + quote(w.executable) + " " + quote(os.Getenv("SDLC_LIVE_CODEX_SHA256")) + " \"$@\"\n"
	}
	for name, body := range map[string]string{"codex": script, "codex.backend": backend} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
	}
}
