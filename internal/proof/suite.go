// Package proof generates external black-box tests from operator specifications
// and measures both revisions without executing candidate code on the host.
package proof

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/runner"
	"github.com/pmenglund/sdlc/internal/workspace"
)

type criterion struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Risk        string `json:"risk"`
	Mode        string `json:"mode,omitempty"`
}

type example struct {
	ID       string   `json:"id"`
	Args     []string `json:"args"`
	Stdout   *string  `json:"stdout"`
	Baseline *string  `json:"baseline_stdout"`
}

type specification struct {
	Version      int `json:"version"`
	Requirements []struct {
		criterion
		Cases []example `json:"cases"`
	} `json:"requirements"`
}

type test struct {
	ID       string   `json:"id"`
	Args     []string `json:"args"`
	Expected string   `json:"expected_sha256"`
	Original string   `json:"original_sha256"`
}

type requirement struct {
	criterion
	Tests []test `json:"tests"`
}

type Suite struct {
	Version       int           `json:"version"`
	Specification string        `json:"specification_digest"`
	Requirements  []requirement `json:"requirements"`
}

func Generate(specPath, out string) (string, error) {
	var spec specification
	digest, err := artifact.Load(specPath, &spec)
	if err != nil {
		return "", err
	}
	s := Suite{Version: spec.Version, Specification: digest}
	for _, r := range spec.Requirements {
		req := requirement{criterion: r.criterion}
		if req.Mode == "" {
			req.Mode = "regression"
		}
		for _, c := range r.Cases {
			if c.Stdout == nil || c.Baseline == nil || len(*c.Stdout) > 16384 || len(*c.Baseline) > 16384 {
				return "", errors.New("each case needs both outputs within 16 KiB")
			}
			req.Tests = append(req.Tests, test{c.ID, c.Args, artifact.Digest([]byte(*c.Stdout)), artifact.Digest([]byte(*c.Baseline))})
		}
		s.Requirements = append(s.Requirements, req)
	}
	if err := s.validate(); err != nil {
		return "", err
	}
	return artifact.Write(out, s)
}

func (s Suite) validate() error {
	id := regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,63}$")
	sha := regexp.MustCompile("^[a-f0-9]{64}$")
	if s.Version != 1 || !sha.MatchString(s.Specification) || len(s.Requirements) == 0 {
		return errors.New("require nonempty v1 suite")
	}
	seen := map[string]bool{}
	count := 0
	for _, r := range s.Requirements {
		if !id.MatchString(r.ID) || seen[r.ID] || strings.TrimSpace(r.Description) == "" || strings.TrimSpace(r.Source) == "" || !ValidRisk(r.Risk) || len(r.Tests) == 0 {
			return errors.New("invalid, duplicate or untested requirement")
		}
		seen[r.ID] = true
		mismatches := 0
		for _, t := range r.Tests {
			count++
			key := r.ID + "/" + t.ID
			if !id.MatchString(t.ID) || seen[key] || count > 128 || len(t.Args) > 64 || !sha.MatchString(t.Expected) || !sha.MatchString(t.Original) {
				return errors.New("invalid, duplicate or excessive tests")
			}
			seen[key] = true
			for _, arg := range t.Args {
				if strings.ContainsRune(arg, 0) || len(arg) > 4096 {
					return errors.New("invalid argument")
				}
			}
			if t.Expected != t.Original {
				mismatches++
			}
		}
		if !(r.Mode == "regression" && mismatches > 0 || r.Mode == "preserve" && mismatches == 0) {
			return errors.New("regression requires a behavioral difference, preserve requires identical outputs")
		}
	}
	return nil
}

func ValidRisk(r string) bool { return len(r) == 2 && r[0] == 'R' && r[1] >= '0' && r[1] <= '3' }

func Load(path, pin string) (Suite, error) {
	var s Suite
	got, err := artifact.Load(path, &s)
	if err != nil {
		return s, err
	}
	if got != pin {
		return s, errors.New("suite digest mismatch")
	}
	return s, s.validate()
}

type Observation struct {
	Requirement string `json:"requirement"`
	Test        string `json:"test"`
	Output      string `json:"output_sha256"`
	Passed      bool   `json:"passed"`
}

type Run struct {
	Source  string        `json:"source_digest"`
	Program string        `json:"program_digest"`
	Results []Observation `json:"results"`
	Passed  int           `json:"requirements_passed"`
}

type Evidence struct {
	Version     int    `json:"version"`
	Base        string `json:"base"`
	Revision    string `json:"revision"`
	SuiteDigest string `json:"suite_digest"`
	SpecDigest  string `json:"specification_digest"`
	Verifier    string `json:"verifier_digest"`
	Go          string `json:"go"`
	Target      string `json:"target"`
	Total       int    `json:"total"`
	Verified    int    `json:"verified"`
	Baseline    Run    `json:"baseline"`
	Candidate   Run    `json:"candidate"`
}

func VerifierDigest() (string, error) {
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func (s Suite) Observe(ctx context.Context, root string, baseline bool) (Run, error) {
	var result Run
	digest, err := workspace.Digest(ctx, root, 64<<20)
	if err != nil {
		return result, err
	}
	g, err := buildGuest(ctx, root)
	if err != nil {
		return result, err
	}
	defer g.close()
	result.Source = digest
	result.Program = g.hash
	for _, r := range s.Requirements {
		all := true
		for _, test := range r.Tests {
			output, err := g.run(ctx, test.Args)
			if err != nil {
				return result, err
			}
			want := test.Expected
			if baseline {
				want = test.Original
			}
			got := artifact.Digest([]byte(output))
			result.Results = append(result.Results, Observation{r.ID, test.ID, got, got == want})
			all = all && got == want
		}
		if all {
			result.Passed++
		}
	}
	after, err := workspace.Digest(ctx, root, 64<<20)
	if err != nil || after != digest {
		return result, errors.New("source changed during verification")
	}
	return result, nil
}

var ErrViolation = errors.New("behavior differs from required observation")

// Check only assigns verified requirements after the entire baseline has
// matched. An unavailable build, runtime trap or timeout cannot count as red.
func Check(ctx context.Context, root, base, revision, path, pin string) (*Evidence, error) {
	s, err := Load(path, pin)
	if err != nil {
		return nil, err
	}
	if err := workspace.Revisions(ctx, root, base, revision); err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp("", "sdlc-proof-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	exe, err := VerifierDigest()
	if err != nil {
		return nil, err
	}
	probe, err := runner.Run(ctx, tmp, "go", "version")
	if err != nil || *probe.ExitCode != 0 || probe.Truncated || !strings.HasPrefix(probe.Stdout, "go version "+runtime.Version()+" ") {
		return nil, errors.New("Go version must match the verifier build")
	}
	ev := &Evidence{Version: 1, Base: base, Revision: revision, SuiteDigest: pin, SpecDigest: s.Specification, Verifier: exe, Go: strings.TrimSpace(probe.Stdout), Target: "wasip1/wasm", Total: len(s.Requirements)}
	for _, commit := range []string{base, revision} {
		dir := filepath.Join(tmp, commit)
		if err := workspace.Committed(ctx, root, commit, dir); err != nil {
			return ev, err
		}
		result, err := s.Observe(ctx, dir, commit == base)
		if err != nil {
			return ev, err
		}
		if commit == base {
			ev.Baseline = result
		} else {
			ev.Candidate = result
			ev.Verified = result.Passed
		}
		if result.Passed != ev.Total {
			return ev, fmt.Errorf("%w for %s", ErrViolation, commit)
		}
	}
	return ev, workspace.Revisions(ctx, root, base, revision)
}
