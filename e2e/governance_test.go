//go:build linux

package e2e_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func digestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func TestTrustedDecision(t *testing.T) {
	p := gateProject(t)
	dir := gateDirectory(t)
	ciFile := ".github/workflows/check.yml"
	if err := os.MkdirAll(filepath.Dir(filepath.Join(p.root, ciFile)), 0700); err != nil {
		t.Fatal(err)
	}
	p.write(t, ciFile, "name: synthetic-verification\non: [push]\njobs:\n  verify:\n    runs-on: ubuntu-latest\n    steps:\n      - run: sdlc verify --ci\n")
	p.write(t, "main.go", wrongTotalSource(t, appSource))
	base := commitGateProject(t, p, "Defective")
	spec := gateInput(t, dir, "spec.json", pricingSpec)
	suite := filepath.Join(dir, "suite.json")
	p.run(t, 0, "passed", "generate", "--spec", spec, "--out", suite)
	p.write(t, "main.go", appSource)
	head := commitGateProject(t, p, "Repair")
	// All refs, keys, artifacts and changes in this test are disposable.
	bare := filepath.Join(dir, "integration.git")
	p.git(t, "clone", "--bare", "--no-local", p.root, bare)
	const ref = "refs/heads/integration"
	p.git(t, "-C", bare, "update-ref", ref, base)
	roles := []string{"ci", "human", "reviewer", "adversarial"}
	pubs := map[string]string{}
	keys := map[string]string{}
	for _, role := range roles {
		public, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		pubs[role] = hex.EncodeToString(public)
		keys[role] = gateInput(t, dir, role+".seed", hex.EncodeToString(private.Seed()))
	}
	policyData := map[string]any{
		"version": 1, "isolated_root_tests": true, "project": "checkout", "suite_digest": digestFile(t, suite), "config_digest": digestFile(t, filepath.Join(p.root, policyPath)),
		"verifier_digest": digestFile(t, binary), "public_keys": pubs,
		"ci":           map[string]any{"enabled": true, "workflow": ciFile, "digest": digestFile(t, filepath.Join(p.root, ciFile))},
		"floors":       []any{map[string]string{"prefix": "main.go", "risk": "R2"}},
		"architecture": map[string]any{"version": 1, "rules": []any{}},
		"merge":        map[string]any{"enabled": true, "bare_repository": bare, "branch": "integration"},
	}
	data, err := json.Marshal(policyData)
	if err != nil {
		t.Fatal(err)
	}
	policy := gateInput(t, dir, "policy.json", string(data))
	pin := digestFile(t, policy)
	evidence := filepath.Join(dir, "record.json")
	shared := []string{"--policy", policy, "--pin", pin, "--revision", head}
	common := append([]string{"--suite", suite, "--base", base}, shared...)
	record := append([]string{"evidence", "--out", evidence}, common...)
	if got := gateResult(t, p, record...).Risk; got != "R2" {
		t.Fatalf("policy floor ignored: %s", got)
	}
	confirm := digestFile(t, evidence)
	if err := os.WriteFile(policy, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	p.run(t, 3, "blocked", record...)
	if err := os.WriteFile(policy, data, 0600); err != nil {
		t.Fatal(err)
	}
	accept := append([]string{"accept", "--evidence", evidence}, common...)
	p.run(t, 3, "blocked", accept...)
	p.run(t, 0, "passed", "verify", "--ci")
	for _, role := range roles {
		signature := filepath.Join(dir, role+".sig")
		sign := append([]string{"endorse", "--evidence", evidence, "--confirm", confirm, "--role", role, "--out", signature}, shared...)
		if role == "ci" {
			p.run(t, 3, "blocked", append(sign, "--key", keys[role], "--passed-checks", "formatting,build,vet")...)
			sign = append(sign, "--passed-checks", "formatting,build,vet,unit")
			p.run(t, 3, "blocked", append(sign, "--key", keys["human"])...)
		}
		p.run(t, 0, "passed", append(sign, "--key", keys[role])...)
		accept = append(accept, "--signature", signature)
		if role != "adversarial" {
			p.run(t, 3, "blocked", accept...)
		}
	}
	p.run(t, 0, "passed", accept...)
	sigData, err := os.ReadFile(accept[len(accept)-1])
	if err != nil {
		t.Fatal(err)
	}
	forged := append([]string{}, accept...)
	forged[len(forged)-1] = gateInput(t, dir, "forged.sig", strings.Replace(string(sigData), `"signature":"`, `"signature":"11`, 1))
	p.run(t, 3, "blocked", forged...)
	original, err := os.ReadFile(evidence)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(evidence, append(original, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	p.run(t, 3, "blocked", accept...)
	if err := os.WriteFile(evidence, original, 0600); err != nil {
		t.Fatal(err)
	}
	merge := append([]string{"merge"}, accept[1:]...)
	p.run(t, 0, "passed", merge...)
	if tip := strings.TrimSpace(p.git(t, "-C", bare, "rev-parse", ref)); tip != head {
		t.Fatal("branch not fast-forwarded")
	}
	p.run(t, 3, "blocked", merge...)
	p.write(t, ciFile, "name: disabled\n")
	changed := commitGateProject(t, p, "Remove CI")
	blocked := append([]string{"evidence", "--out", filepath.Join(dir, "disabled.json")}, common...)
	blocked[len(blocked)-1] = changed
	p.run(t, 3, "blocked", blocked...)
}
