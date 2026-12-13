package governance

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"

	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/workspace"
)

type Floor struct {
	Prefix string `json:"prefix"`
	Risk   string `json:"risk"`
}

type Change struct {
	Path      string `json:"path"`
	Risk      string `json:"risk"`
	Protected bool   `json:"protected,omitempty"`
}

func codeRisk(path string) string {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return "R3"
	}
	risk := "R1"
	for _, imp := range f.Imports {
		p := strings.Trim(imp.Path.Value, "\x22\x60")
		switch {
		case strings.HasPrefix(p, "crypto/"), p == "os/exec", p == "unsafe", p == "syscall":
			return "R3"
		case p == "sync", p == "sync/atomic", p == "database/sql":
			risk = "R2"
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if risk == "R3" {
			return false
		}
		switch x := n.(type) {
		case *ast.GoStmt, *ast.ChanType, *ast.SelectStmt:
			risk = "R2"
		case *ast.FuncDecl:
			if x.Name.IsExported() {
				risk = "R2"
			}
		case *ast.TypeSpec:
			if x.Name.IsExported() {
				risk = "R2"
			}
		case *ast.ValueSpec:
			for _, name := range x.Names {
				if name.IsExported() {
					risk = "R2"
				}
			}
		case *ast.CallExpr:
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Remove" || sel.Sel.Name == "RemoveAll" || sel.Sel.Name == "Truncate") {
				risk = "R3"
			}
		}
		return risk != "R3"
	})
	return risk
}

func classify(path, original, candidate string) Change {
	lower := strings.ToLower(path)
	top, _, _ := strings.Cut(lower, "/")
	c := Change{Path: path, Risk: "R3"}
	switch top {
	case ".sdlc", ".github", ".codex", ".agents", "acceptance", "e2e", "agents.md":
		c.Protected = true
		return c
	}
	if strings.HasSuffix(lower, "_test.go") {
		if _, err := os.Lstat(filepath.Join(original, path)); err == nil {
			c.Protected = true
			return c
		}
	}
	for _, term := range []string{"auth", "security", "credential", "secret", "permission", "policy", "trust", "governance"} {
		if strings.Contains(lower, term) {
			return c
		}
	}
	switch {
	case strings.HasSuffix(lower, ".md"):
		c.Risk = "R0"
	case strings.HasSuffix(lower, ".go"):
		c.Risk = "R1"
	case lower == "go.mod" || lower == "go.sum":
		c.Risk = "R2"
	default:
		return c
	}
	for _, dir := range []string{original, candidate} {
		file := filepath.Join(dir, path)
		info, err := os.Lstat(file)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0111 != 0 {
			c.Risk = "R3"
			return c
		}
		if strings.HasSuffix(lower, ".go") {
			c.Risk = max(c.Risk, codeRisk(file))
		}
	}
	return c
}

func Risk(ctx context.Context, root, base, revision string, floors []Floor) (string, []Change, error) {
	for _, f := range floors {
		if !proof.ValidRisk(f.Risk) || !filepath.IsLocal(f.Prefix) || filepath.Clean(f.Prefix) != f.Prefix {
			return "", nil, errors.New("invalid project risk floor")
		}
	}
	if err := workspace.Revisions(ctx, root, base, revision); err != nil {
		return "", nil, err
	}
	tmp, err := os.MkdirTemp("", "sdlc-risk-*")
	if err != nil {
		return "", nil, err
	}
	defer os.RemoveAll(tmp)
	original, candidate := filepath.Join(tmp, "before"), filepath.Join(tmp, "after")
	if err := workspace.Committed(ctx, root, base, original); err != nil {
		return "", nil, err
	}
	if err := workspace.Committed(ctx, root, revision, candidate); err != nil {
		return "", nil, err
	}
	paths, err := workspace.Changes(ctx, root, base, revision)
	if err != nil {
		return "", nil, err
	}
	risk := "R0"
	var changes []Change
	for _, p := range paths {
		if err := ctx.Err(); err != nil {
			return "", nil, err
		}
		c := classify(p, original, candidate)
		for _, f := range floors {
			if f.Prefix == "." || p == f.Prefix || strings.HasPrefix(p, f.Prefix+"/") {
				c.Risk = max(c.Risk, f.Risk)
			}
		}
		risk = max(risk, c.Risk)
		changes = append(changes, c)
	}
	return risk, changes, nil
}
