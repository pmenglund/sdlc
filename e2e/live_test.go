//go:build linux && trials && live

package e2e_test

import (
	"os"
	"strconv"
	"testing"
)

// Live dispatch cannot be enabled by an environment variable in normal CI.
func TestLiveTrials(t *testing.T) {
	w := trialWorker{os.Getenv("SDLC_LIVE_CODEX"), os.Getenv("SDLC_LIVE_CODEX_HOME"), os.Getenv("SDLC_LIVE_MODEL"), os.Getenv("SDLC_USD_PER_MILLION"), os.Getenv("SDLC_USD_PER_HOUR")}
	if os.Getenv("SDLC_LIVE") != "1" || !w.live() || w.home == "" || w.model == "" || os.Getenv("SDLC_TRIAL_REPORT") == "" {
		t.Fatal("live trials require explicit consent, a pinned worker, model, dedicated login home, prices and private report path")
	}
	for _, rate := range []string{w.price, w.hourly} {
		v, err := strconv.ParseFloat(rate, 64)
		if err != nil || !(v > 0 && v <= 1e9) {
			t.Fatal("provide positive model and worker prices")
		}
	}
	w.preflight(t)
	runTrials(t, w)
}
