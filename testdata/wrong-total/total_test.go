package pricing_test

import (
	"testing"

	"example.org/pricing"
)

func TestTotal(t *testing.T) {
	if got := pricing.Total(125, 3); got != 375 {
		t.Errorf("three items at 125 cents cost %d cents, want 375", got)
	}
}
