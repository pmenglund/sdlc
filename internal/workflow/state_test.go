package workflow

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pmenglund/sdlc/internal/agent"
	"github.com/pmenglund/sdlc/internal/config"
	"github.com/pmenglund/sdlc/internal/verification"
)

func testPlan() Plan {
	return Plan{ID: "task", Created: time.Now().UTC(), Original: "original",
		Options: Options{Intent: "intent.md", MaxAttempts: 2, MaxEvents: 64, MaxConcurrent: 1, Timeout: time.Minute, AgentTimeout: time.Second, Reasoning: "medium", BackendVersion: "v1", MaxBytes: 10000},
		Policy:  config.Config{Version: 1, Required: []string{"formatting", "build", "vet", "unit"}, TimeoutSeconds: 10}}
}

func passed() []verification.Result {
	var results []verification.Result
	for _, name := range testPlan().Policy.Required {
		results = append(results, verification.Result{Name: name, Status: verification.Passed, ExitCode: new(0)})
	}
	return results
}

func TestTransitionGuards(t *testing.T) {
	plan := testPlan()
	events := []Event{
		{Kind: "start", Effect: "baseline"},
		{Kind: "finish", Effect: "baseline", Digest: "original", Checks: passed()},
		{Kind: "start", Effect: "implement-1"},
		{Kind: "finish", Effect: "implement-1", Digest: "changed", Agent: &agent.Result{Status: "implemented", ExitCode: new(0)}},
		{Kind: "start", Effect: "verify-1"},
		{Kind: "finish", Effect: "verify-1", Digest: "changed", Checks: passed()},
		{Kind: "review"},
	}
	for i := range events {
		events[i].At = plan.Created
	}
	for i := range events {
		changed := append([]Event{}, events...)
		changed = append(changed[:i], changed[i+1:]...)
		if i == len(events)-1 {
			changed = append(changed, Event{Kind: "accept", At: plan.Created})
		}
		if _, err := (journal{1, plan, changed}).replay(); err == nil {
			t.Fatalf("skipped prerequisite %d", i)
		}
	}
	s, err := (journal{1, plan, events}).replay()
	if err != nil || s.State != AwaitingApproval || s.Attempts != 1 {
		t.Fatalf("%+v %v", s, err)
	}
	for _, mutation := range []func(*Event){
		func(e *Event) { e.Digest = "wrong revision" },
		func(e *Event) { e.Checks = e.Checks[:3] },
		func(e *Event) { e.Checks[2].Status = verification.Skipped },
		func(e *Event) { e.Checks[0].ExitCode = nil },
		func(e *Event) { e.Effect = "verify-2" },
	} {
		bad := append([]Event{}, events...)
		bad[5].Checks = passed()
		mutation(&bad[5])
		if _, err := (journal{1, plan, bad}).replay(); err == nil {
			t.Fatal("accepted inconsistent evidence")
		}
	}
}

func TestPersistence(t *testing.T) {
	project := t.TempDir()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	p := testPlan()
	p.Workspace = filepath.Join(root, p.ID, "candidate")
	p.Project = project
	s, err := openStore(root, p.ID, project, true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.handle.Close()
	if err := s.lock(); err != nil {
		t.Fatal(err)
	}
	s.data = journal{Version: 1, Plan: p}
	if _, err := s.save(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.record(Event{Kind: "start", Effect: "baseline"}); err != nil {
		t.Fatal(err)
	}
	reader, err := openStore(root, p.ID, project, false)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.handle.Close()
	if err := reader.lock(); err == nil {
		t.Fatal("concurrent writer")
	}
	view, err := reader.load(project)
	if err != nil || view.InFlight != "baseline" || view.State != Baseline {
		t.Fatalf("%+v %v", view, err)
	}
	if _, err := reader.load("other"); err == nil {
		t.Fatal("wrong project")
	}
	path := filepath.Join(s.dir, "journal.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{strings.Replace(string(b), "baseline", "review", 1), "{", string(b) + string(b)} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := reader.load(project); err == nil {
			t.Fatal("invalid journal accepted")
		}
	}
}
