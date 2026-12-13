package proof

import (
	"strings"
	"testing"
)

func TestSuiteGuards(t *testing.T) {
	x, y := strings.Repeat("a", 64), strings.Repeat("b", 64)
	original := requirement{criterion: criterion{"price", "price", "spec.md", "R1", "regression"}, Tests: []test{{"one", nil, x, y}}}
	for _, modify := range []func(*requirement){
		func(r *requirement) { r.Tests = nil },
		func(r *requirement) { r.Mode = "preserve" },
		func(r *requirement) { r.Risk = "R-1" },
		func(r *requirement) { r.Tests[0].Original = x },
		func(r *requirement) { r.Tests = append(r.Tests, r.Tests[0]) },
	} {
		r := original
		r.Tests = append([]test{}, original.Tests...)
		modify(&r)
		if (Suite{1, x, []requirement{r}}).validate() == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	if (Suite{1, x, []requirement{original, original}}).validate() == nil {
		t.Fatal("duplicate requirement")
	}
}
