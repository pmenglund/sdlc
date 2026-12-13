//go:build linux && trials

package e2e_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All authority here is disposable. Exercise the actual decision, signature,
// isolated proof and compare-and-swap, with no shared credentials or remotes.
func approveTrial(t *testing.T, original project, dir, base, suite, exported, image string) []string {
	p := original
	p.root = exported
	p.git(t, "init", "-q")
	p.git(t, "fetch", "--no-tags", original.root, base)
	p.git(t, "update-ref", "HEAD", base)
	head := commitGateProject(t, p, "Candidate from verified export")
	if image == "" {
		p.verify(t, "")
	} else {
		p.run(t, 0, "passed", "worker", "--image", image).assertChecks(t, coreChecks(), "")
	}
	bare := filepath.Join(dir, "integration.git")
	p.git(t, "clone", "--bare", "--no-local", p.root, bare)
	const ref = "refs/heads/trial"
	p.git(t, "-C", bare, "update-ref", ref, base)
	pub, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(secret)
	policy := map[string]any{
		"version": 1, "isolated_root_tests": true, "project": "trial", "suite_digest": digestFile(t, suite), "config_digest": digestFile(t, filepath.Join(original.root, policyPath)),
		"verifier_digest": digestFile(t, binary), "public_keys": map[string]string{"ci": hex.EncodeToString(pub)}, "auto_accept": true,
		"ci":           map[string]any{"enabled": true, "workflow": trialCI, "digest": digestFile(t, filepath.Join(original.root, trialCI))},
		"architecture": map[string]any{"version": 1, "rules": []any{}},
		"merge":        map[string]any{"enabled": true, "bare_repository": bare, "branch": "trial"},
	}
	data, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	path := gateInput(t, dir, "policy.json", string(data))
	shared := []string{"--policy", path, "--pin", digestFile(t, path), "--revision", head}
	proof := append([]string{"--suite", suite, "--base", base}, shared...)
	evidence := filepath.Join(dir, "evidence.json")
	observed := gateResult(t, p, append([]string{"evidence", "--out", evidence}, proof...)...)
	if observed.Risk != "R1" || observed.Evidence.Verified != 1 {
		t.Fatal("unexpected risk or evidence")
	}
	key := gateInput(t, dir, "ci.seed", hex.EncodeToString(secret.Seed()))
	signature := filepath.Join(dir, "ci.sig")
	sign := append([]string{"endorse", "--role", "ci", "--key", key, "--confirm", digestFile(t, evidence), "--evidence", evidence, "--out", signature, "--passed-checks", strings.Join(coreChecks(), ",")}, shared...)
	p.run(t, 0, "passed", sign...)
	if err := os.Remove(key); err != nil {
		t.Fatal(err)
	}
	signed := append(proof, "--evidence", evidence, "--signature", signature)
	p.run(t, 0, "passed", append([]string{"accept"}, signed...)...)
	p.run(t, 0, "passed", append([]string{"merge"}, signed...)...)
	if strings.TrimSpace(p.git(t, "-C", bare, "rev-parse", ref)) != head {
		t.Fatal("unexpected integration tip")
	}
	// Advance only the original throwaway checkout to reproduce the decision
	// for report and benchmark. A real consumer controls its own checkout.
	original.git(t, "fetch", "--no-tags", bare, ref)
	original.git(t, "merge", "--ff-only", head)
	return signed
}
