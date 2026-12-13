package governance

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/runner"
	"github.com/pmenglund/sdlc/internal/workspace"
)

type CI struct {
	GitHub   *GitHub `json:"github,omitempty"`
	Enabled  bool    `json:"enabled"`
	Workflow string  `json:"workflow"`
	Digest   string  `json:"digest"`
}

type Merge struct {
	Enabled bool   `json:"enabled"`
	Bare    string `json:"bare_repository"`
	Branch  string `json:"branch"`
}

type Policy struct {
	Pulls         *PullPolicy       `json:"pull_requests,omitempty"`
	IsolatedTests bool              `json:"isolated_root_tests,omitempty"`
	Version       int               `json:"version"`
	Project       string            `json:"project"`
	Suite         string            `json:"suite_digest"`
	Config        string            `json:"config_digest"`
	Verifier      string            `json:"verifier_digest"`
	CI            CI                `json:"ci"`
	Architecture  Architecture      `json:"architecture"`
	Floors        []Floor           `json:"floors,omitempty"`
	Keys          map[string]string `json:"public_keys"`
	AutoAccept    bool              `json:"auto_accept"`
	Merge         Merge             `json:"merge"`
}

type Statement struct {
	TestBinary string          `json:"test_binary_digest,omitempty"`
	Version    int             `json:"version"`
	Project    string          `json:"project"`
	Policy     string          `json:"policy_digest"`
	Risk       string          `json:"risk"`
	Changes    []Change        `json:"changes"`
	Required   []string        `json:"required_checks"`
	Proof      *proof.Evidence `json:"proof"`
}

type Gate struct {
	transport                                        http.RoundTripper
	RunID                                            int64
	PolicyPath, Pin, Suite, Base, Revision, Evidence string
	Signatures                                       []string
}

func (g Gate) policy() (Policy, error) {
	var p Policy
	got, err := artifact.Load(g.PolicyPath, &p)
	if err != nil {
		return p, err
	}
	if got != g.Pin || p.Version != 1 || strings.TrimSpace(p.Project) == "" {
		return p, errors.New("invalid or unpinned policy")
	}
	if !p.CI.Enabled || !strings.HasPrefix(p.CI.Workflow, ".github/workflows/") || filepath.Clean(p.CI.Workflow) != p.CI.Workflow || len(p.CI.Digest) != 64 {
		return p, errors.New("required protected CI is disabled or unspecified")
	}
	if p.CI.GitHub != nil {
		if err := p.CI.GitHub.validate(); err != nil {
			return p, err
		}
	}
	if err := p.Architecture.validate(); err != nil {
		return p, err
	}
	seen := map[string]bool{}
	for role, k := range p.Keys {
		key, err := hex.DecodeString(k)
		if err != nil || len(key) != ed25519.PublicKeySize || seen[string(key)] || !validRole(role) {
			return p, errors.New("distinct valid role keys required")
		}
		seen[string(key)] = true
	}
	if p.Keys["ci"] == "" {
		return p, errors.New("missing trusted CI public key")
	}
	return p, nil
}

func (g Gate) measure(ctx context.Context, p Policy) (*Statement, error) {
	risk, changes, err := Risk(ctx, ".", g.Base, g.Revision, p.Floors)
	if err != nil {
		return nil, err
	}
	for _, c := range changes {
		if c.Protected {
			return nil, fmt.Errorf("protected file changed: %q", c.Path)
		}
	}
	suite, err := proof.Load(g.Suite, p.Suite)
	if err != nil {
		return nil, err
	}
	for _, r := range suite.Requirements {
		risk = max(risk, r.Risk)
	}
	tmp, err := os.MkdirTemp("", "sdlc-policy-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	dir := filepath.Join(tmp, "source")
	if err := workspace.Committed(ctx, ".", g.Revision, dir); err != nil {
		return nil, err
	}
	for _, control := range []struct{ path, pin string }{{config.Path, p.Config}, {p.CI.Workflow, p.CI.Digest}} {
		data, err := os.ReadFile(filepath.Join(dir, control.path))
		if err != nil || len(data) == 0 || artifact.Digest(data) != control.pin {
			return nil, errors.New("pinned check policy or CI workflow missing or changed")
		}
	}
	cfg, err := config.Load(dir)
	if err != nil {
		return nil, err
	}
	if err := p.Architecture.Check(ctx, dir); err != nil {
		return nil, err
	}
	ev, err := proof.Check(ctx, ".", g.Base, g.Revision, g.Suite, p.Suite)
	if err != nil {
		return nil, err
	}
	if ev.Verifier != p.Verifier {
		return nil, errors.New("unapproved verifier binary")
	}
	stmt := &Statement{Version: 1, Project: p.Project, Policy: g.Pin, Risk: risk, Changes: changes, Required: cfg.Required, Proof: ev}
	if p.IsolatedTests {
		stmt.TestBinary, err = proof.IsolatedTests(ctx, dir)
		if err != nil {
			return nil, err
		}
	}
	return stmt, nil
}

// Record is deliberately unsigned. Only the separate CI issuer and authorized
// reviewers can make the attestations needed by Decide.
func (g Gate) Record(ctx context.Context, out string) (*Statement, string, error) {
	p, err := g.policy()
	if err != nil {
		return nil, "", err
	}
	stmt, err := g.measure(ctx, p)
	if err != nil {
		return nil, "", err
	}
	d, err := artifact.Write(out, stmt)
	return stmt, d, err
}

func validRole(role string) bool {
	switch role {
	case "ci", "human", "reviewer", "adversarial":
		return true
	}
	return false
}

func roles(risk string, auto bool) []string {
	required := []string{"ci"}
	if risk >= "R2" {
		required = append(required, "reviewer", "adversarial")
	}
	if !auto || risk >= "R2" {
		required = append(required, "human")
	}
	return required
}

type decision struct {
	Role     string   `json:"role"`
	Project  string   `json:"project"`
	Revision string   `json:"revision"`
	Policy   string   `json:"policy_digest"`
	Evidence string   `json:"evidence_digest"`
	Checks   []string `json:"checks,omitempty"`
	Issued   int64    `json:"issued_unix"`
}

type signature struct {
	Decision  decision `json:"decision"`
	Signature string   `json:"signature"`
}

func (d decision) message() ([]byte, error) {
	b, err := json.Marshal(d, json.Deterministic(true))
	return append([]byte("sdlc/approval/v1\n"), b...), err
}

// Endorse is an explicit authority action on a trusted host. The CI issuer
// must obtain the actual passed gates from its protected job controller.
func (g Gate) Endorse(role, keyPath, confirm, checks, out string) (string, error) {
	p, err := g.policy()
	if err != nil {
		return "", err
	}
	var stmt Statement
	pin, err := artifact.Load(g.Evidence, &stmt)
	if err != nil {
		return "", err
	}
	if !validRole(role) || confirm != pin || stmt.Policy != g.Pin || stmt.Project != p.Project || stmt.Proof == nil || g.Revision != stmt.Proof.Revision || stmt.Proof.Total == 0 || stmt.Proof.Verified != stmt.Proof.Total {
		return "", errors.New("role or confirmed evidence mismatch")
	}
	d := decision{Role: role, Project: p.Project, Revision: g.Revision, Policy: g.Pin, Evidence: pin, Issued: time.Now().Unix()}
	if role == "ci" {
		d.Checks = strings.Split(checks, ",")
		if len(stmt.Required) == 0 || !slices.Equal(d.Checks, stmt.Required) {
			return "", errors.New("CI must confirm every required check in order")
		}
	} else if checks != "" {
		return "", errors.New("only CI confirms check results")
	}
	secret, err := artifact.ReadSecret(keyPath)
	if err != nil {
		return "", err
	}
	defer clear(secret)
	seed := make([]byte, ed25519.SeedSize)
	defer clear(seed)
	secret = bytes.TrimSpace(secret)
	if len(secret) != hex.EncodedLen(len(seed)) {
		return "", errors.New("expected hex Ed25519 seed")
	}
	if _, err := hex.Decode(seed, secret); err != nil {
		return "", errors.New("expected hex Ed25519 seed")
	}
	key := ed25519.NewKeyFromSeed(seed)
	defer clear(key)
	if hex.EncodeToString(key.Public().(ed25519.PublicKey)) != p.Keys[role] {
		return "", errors.New("key not authorized for role")
	}
	message, err := d.message()
	if err != nil {
		return "", err
	}
	return artifact.Write(out, signature{d, hex.EncodeToString(ed25519.Sign(key, message))})
}

func (g Gate) authorize(p Policy, stmt Statement, pin string) error {
	seen := map[string]bool{}
	for _, file := range g.Signatures {
		var sig signature
		if _, err := artifact.Load(file, &sig); err != nil {
			return err
		}
		d := sig.Decision
		now := time.Now().Unix()
		if !validRole(d.Role) || seen[d.Role] || d.Policy != g.Pin || d.Evidence != pin || d.Revision != g.Revision || d.Project != p.Project || d.Issued > now || d.Issued < now-86400 {
			return errors.New("stale, duplicate or mismatched approval")
		}
		if d.Role == "ci" && !slices.Equal(d.Checks, stmt.Required) || d.Role != "ci" && len(d.Checks) > 0 {
			return errors.New("required checks not confirmed")
		}
		key, err := hex.DecodeString(p.Keys[d.Role])
		if err != nil || len(key) != ed25519.PublicKeySize {
			return errors.New("unknown approval authority")
		}
		raw, err := hex.DecodeString(sig.Signature)
		if err != nil {
			return errors.New("invalid signature encoding")
		}
		msg, err := d.message()
		if err != nil || !ed25519.Verify(key, msg, raw) {
			return errors.New("invalid approval signature")
		}
		seen[d.Role] = true
	}
	for _, role := range roles(stmt.Risk, p.AutoAccept) {
		if !seen[role] {
			return fmt.Errorf("missing %s approval", role)
		}
	}
	return nil
}

// Decide authenticates exact bytes and independently reproduces observations.
// Even correctly signed data cannot replace fresh measurements.
func (g Gate) Decide(ctx context.Context, merge bool) (*Statement, error) {
	p, err := g.policy()
	if err != nil {
		return nil, err
	}
	if merge && !p.Merge.Enabled {
		return nil, errors.New("merge disabled")
	}
	var saved Statement
	pin, err := artifact.Load(g.Evidence, &saved)
	if err != nil {
		return nil, err
	}
	if saved.Proof == nil || saved.Policy != g.Pin || saved.Project != p.Project || saved.Proof.Revision != g.Revision || saved.Proof.Base != g.Base || !proof.ValidRisk(saved.Risk) {
		return nil, errors.New("evidence identity mismatch")
	}
	if err := g.authorize(p, saved, pin); err != nil {
		return nil, err
	}
	fresh, err := g.measure(ctx, p)
	if err != nil {
		return nil, err
	}
	b, err := json.Marshal(fresh, json.Deterministic(true))
	if err != nil || artifact.Digest(append(b, '\n')) != pin {
		return nil, errors.New("evidence failed independent reproduction")
	}
	if p.CI.GitHub != nil {
		if err := p.CI.GitHub.check(ctx, g.transport, p.CI.Workflow, g.Revision, g.RunID); err != nil {
			return nil, err
		}
	} else if g.RunID != 0 {
		return nil, errors.New("no GitHub authority configured for this run ID")
	}
	if merge {
		if err := g.advance(ctx, p.Merge); err != nil {
			return nil, err
		}
	}
	return fresh, nil
}

// Only advance a configured bare integration repository already holding both
// commits. The old tip comparison is part of the atomic Git ref update.
func (g Gate) advance(ctx context.Context, target Merge) error {
	if !target.Enabled || !filepath.IsAbs(target.Bare) || target.Branch == "" {
		return errors.New("no approved local merge destination")
	}
	ref := "refs/heads/" + target.Branch
	real, err := filepath.EvalSymlinks(target.Bare)
	if err != nil || real != target.Bare {
		return errors.New("merge destination must be canonical without links")
	}
	git := func(args ...string) (runner.Result, error) {
		return runner.Run(ctx, target.Bare, "git", append([]string{"--no-replace-objects"}, args...)...)
	}
	for _, check := range []struct {
		args   []string
		code   int
		output string
	}{
		{[]string{"rev-parse", "--is-bare-repository"}, 0, "true\n"},
		{[]string{"rev-parse", "--absolute-git-dir"}, 0, target.Bare + "\n"},
		{[]string{"check-ref-format", ref}, 0, ""},
		{[]string{"symbolic-ref", "-q", ref}, 1, ""},
		{[]string{"merge-base", "--is-ancestor", g.Base, g.Revision}, 0, ""},
		{[]string{"update-ref", "--no-deref", ref, g.Revision, g.Base}, 0, ""},
	} {
		out, err := git(check.args...)
		if err != nil || out.Truncated || *out.ExitCode != check.code || out.Stdout != check.output {
			return errors.New("cannot fast-forward approved direct branch in bare repository at expected base")
		}
	}
	return nil
}
