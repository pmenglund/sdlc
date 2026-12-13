package governance

import (
	"slices"
	"testing"
)

func TestAuthority(t *testing.T) {
	for _, tc := range []struct {
		risk     string
		auto     bool
		expected []string
	}{
		{"R0", true, []string{"ci"}}, {"R1", false, []string{"ci", "human"}},
		{"R2", true, []string{"ci", "reviewer", "adversarial", "human"}},
		{"R3", false, []string{"ci", "reviewer", "adversarial", "human"}},
	} {
		if !slices.Equal(roles(tc.risk, tc.auto), tc.expected) {
			t.Fatal(tc)
		}
	}
	if _, err := (Gate{}).policy(); err == nil {
		t.Fatal("no policy accepted")
	}
}

func TestImportRules(t *testing.T) {
	for _, bad := range []string{"", "/abs", "../p", "foo//bar", "a/*", "a/.../b", "a/..", "a/**"} {
		if validPattern(bad) {
			t.Errorf("accepted %q", bad)
		}
	}
	only := Rule{Package: "domain/...", Allow: []string{"api/..."}}
	if !only.denies("other", "domain") || only.denies("api/v2", "domain/sub") || only.denies("other", "domainx") {
		t.Fatal("allowlist boundary")
	}
	if !(Rule{Package: "...", Forbid: []string{"domain/..."}}).denies("api", "domain") {
		t.Fatal("deny did not take priority")
	}
}
