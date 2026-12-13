// Package governance applies policy held outside the candidate repository.
package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/runner"
)

type Rule struct {
	Package string   `json:"package"`
	Forbid  []string `json:"forbid_imports,omitempty"`
	Allow   []string `json:"allow_importers,omitempty"`
}

type Architecture struct {
	Version int    `json:"version"`
	Rules   []Rule `json:"rules"`
}

func validPattern(p string) bool {
	if p == "." || p == "..." {
		return true
	}
	base := strings.TrimSuffix(p, "/...")
	if base == "" || base == "." || path.IsAbs(base) || path.Clean(base) != base || strings.ContainsAny(base, "*?[]\\ \n\t") || strings.Contains(base, "..") {
		return false
	}
	return true
}

func matches(pattern, pkg string) bool {
	if pattern == "..." {
		return true
	}
	base, tree := strings.CutSuffix(pattern, "/...")
	return base == pkg || tree && strings.HasPrefix(pkg, base+"/")
}

func (a Architecture) validate() error {
	if a.Version != 1 || len(a.Rules) > 128 {
		return errors.New("invalid architecture rules")
	}
	for _, r := range a.Rules {
		if !validPattern(r.Package) || len(r.Allow)+len(r.Forbid) == 0 {
			return errors.New("invalid package rule")
		}
		for _, list := range [][]string{r.Allow, r.Forbid} {
			for _, p := range list {
				if !validPattern(p) {
					return errors.New("invalid package pattern")
				}
			}
		}
	}
	return nil
}

func (r Rule) denies(from, to string) bool {
	if matches(r.Package, from) {
		for _, p := range r.Forbid {
			if matches(p, to) {
				return true
			}
		}
	}
	if matches(r.Package, to) && len(r.Allow) > 0 {
		for _, p := range r.Allow {
			if matches(p, from) {
				return false
			}
		}
		return true
	}
	return false
}

// Check direct module-local imports, including internal and external tests.
// Missing package data cannot establish an architecture pass.
func (a Architecture) Check(ctx context.Context, dir string) error {
	if err := a.validate(); err != nil {
		return err
	}
	module, err := proof.Module(ctx, dir)
	if err != nil {
		return err
	}
	local := func(p string) string {
		if p == module {
			return "."
		}
		if strings.HasPrefix(p, module+"/") {
			return strings.TrimPrefix(p, module+"/")
		}
		return ""
	}
	out, err := runner.RunWith(ctx, dir, "go", runner.Options{StdoutLimit: 4 << 20}, "list", "-mod=readonly", "-deps", "-json=ImportPath,Imports,TestImports,XTestImports", "./...")
	if err != nil || out.Truncated || *out.ExitCode != 0 {
		return errors.New("dependency graph unavailable or truncated")
	}
	decoder := json.NewDecoder(strings.NewReader(out.Stdout))
	packages := 0
	for {
		var node struct {
			ImportPath                         string
			Imports, TestImports, XTestImports []string
		}
		if err := decoder.Decode(&node); err == io.EOF {
			break
		} else if err != nil || node.ImportPath == "" {
			return errors.New("incomplete dependency graph")
		}
		from := local(node.ImportPath)
		if from == "" {
			continue
		}
		packages++
		for _, set := range [][]string{node.Imports, node.TestImports, node.XTestImports} {
			for _, dep := range set {
				to := local(dep)
				if to == "" {
					continue
				}
				for _, r := range a.Rules {
					if r.denies(from, to) {
						return fmt.Errorf("%w: forbidden import %q -> %q", proof.ErrViolation, from, to)
					}
				}
			}
		}
	}
	if packages == 0 {
		return errors.New("no module packages observed")
	}
	return nil
}
