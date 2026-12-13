package governance

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pmenglund/sdlc/internal/artifact"
	"github.com/pmenglund/sdlc/internal/proof"
)

func TestPullLifecycle(t *testing.T) {
	t.Setenv("SDLC_GITHUB_TOKEN", "fixture")
	const workflow = ".github/workflows/verify.yml"
	base, head, other := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	for _, mode := range []string{"success", "branch-conflict", "fork", "stale-base", "pending", "failed", "incomplete", "stale-run", "unprotected", "non-strict", "blocked", "head-moved", "denied", "redirect", "unconfirmed"} {
		t.Run(mode, func(t *testing.T) {
			created, opened := false, false
			merges, requests, prReads := 0, 0, 0
			gh := GitHub{Repository: "demo/service", Branch: "sdlc/feature", Job: "go", Steps: []string{"Verify"}}
			transport := fixtureTransport(func(q *http.Request) (*http.Response, error) {
				requests++
				if q.URL.Host != "api.github.com" || q.URL.Scheme != "https" || q.Header.Get("Authorization") != "Bearer fixture" {
					t.Fatal("wrong authenticated destination")
				}
				code, data := 200, ""
				path := strings.TrimPrefix(q.URL.Path, "/repos/demo/service/")
				pr := fmt.Sprintf(`{"number":7,"state":"open","draft":false,"mergeable":true,"mergeable_state":"clean","head":{"ref":"sdlc/feature","sha":"%s","repo":{"full_name":"demo/service"}},"base":{"ref":"main","sha":"%s","repo":{"full_name":"demo/service"}}}`, head, base)
				switch q.Method + " " + path {
				case "GET branches/main":
					data = fmt.Sprintf(`{"name":"main","protected":true,"commit":{"sha":"%s"}}`, base)
					if mode == "stale-base" {
						data = strings.Replace(data, base, other, 1)
					}
					if mode == "unprotected" {
						data = strings.Replace(data, "true", "false", 1)
					}
					if mode == "denied" {
						code = 403
					}
					if mode == "redirect" {
						code = 307
					}
				case "GET branches/sdlc/feature":
					data = fmt.Sprintf(`{"name":"sdlc/feature","commit":{"sha":"%s"}}`, head)
					if mode == "branch-conflict" {
						data = strings.Replace(data, head, other, 1)
					} else if !created {
						code = 404
					}
				case "POST git/refs":
					if created {
						t.Fatal("recreated branch")
					}
					code, created = 201, true
					var body map[string]string
					if json.UnmarshalRead(q.Body, &body) != nil || body["sha"] != head || body["ref"] != "refs/heads/sdlc/feature" {
						t.Fatal("bad ref")
					}
					data = fmt.Sprintf(`{"ref":"refs/heads/sdlc/feature","object":{"sha":"%s"}}`, head)
				case "GET pulls":
					if q.URL.Query().Get("head") != "demo:sdlc/feature" {
						t.Fatal("missing branch filter")
					}
					data = "[]"
					if opened {
						data = "[" + pr + "]"
					}
				case "POST pulls":
					if !created || opened {
						t.Fatal("unexpected PR create")
					}
					code, opened, data = 201, true, pr
				case "GET pulls/7":
					prReads++
					data = pr
					if mode == "fork" {
						data = strings.Replace(data, "demo/service", "fork/service", 1)
					}
					if mode == "head-moved" && prReads > 1 {
						data = strings.Replace(data, head, other, 1)
					}
					if mode == "blocked" {
						data = strings.Replace(data, "clean", "blocked", 1)
					}
				case "GET actions/runs":
					if q.URL.Query().Get("branch") != gh.Branch || q.URL.Query().Get("head_sha") != head {
						t.Fatal("missing CI filters")
					}
					data = `{"total_count":1,"workflow_runs":[{"path":".github/workflows/verify.yml","id":5,"run_number":45,"conclusion":"success","status":"completed"}]}`
					if mode == "pending" {
						data = strings.Replace(data, "completed", "queued", 1)
					}
					if mode == "failed" {
						data = strings.Replace(data, "success", "failure", 1)
					}
					if mode == "incomplete" {
						data = strings.Replace(data, ":1,", ":2,", 1)
					}
				case "GET actions/runs/5":
					data = fmt.Sprintf(`{"id":5,"workflow_id":8,"head_branch":"sdlc/feature","head_repository":{"full_name":"demo/service"},"head_sha":"%s","event":"push","path":".github/workflows/verify.yml","status":"completed","conclusion":"success"}`, head)
					if mode == "stale-run" {
						data = strings.Replace(data, head, other, 1)
					}
				case "GET actions/workflows/8":
					data = `{"path":".github/workflows/verify.yml","state":"active"}`
				case "GET actions/runs/5/jobs":
					data = fmt.Sprintf(`{"total_count":1,"jobs":[{"name":"go","head_sha":"%s","status":"completed","conclusion":"success","steps":[{"name":"Verify","status":"completed","conclusion":"success"}]}]}`, head)
				case "GET branches/main/protection/required_status_checks":
					data = `{"strict":true,"contexts":["go"]}`
					if mode == "non-strict" {
						data = strings.Replace(data, "true", "false", 1)
					}
				case "PUT pulls/7/merge":
					merges++
					var body map[string]string
					if json.UnmarshalRead(q.Body, &body) != nil || body["sha"] != head {
						t.Fatal("merge lacked expected head")
					}
					data = fmt.Sprintf(`{"merged":true,"sha":"%s"}`, other)
					if mode == "unconfirmed" {
						data = `{"merged":false}`
					}
				default:
					t.Fatalf("unexpected %s %s", q.Method, path)
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(data)), Header: http.Header{"Location": {"https://other.invalid/"}}}, nil
			})
			remote := remote{gh, transport, "main", base, head, workflow}
			ctx := t.Context()
			got, err := remote.open(ctx, false)
			if err == nil {
				got, err = remote.open(ctx, false)
			}
			if err == nil {
				got, err = remote.observe(ctx, got.Number)
			}
			if mode == "pending" || mode == "failed" {
				if err != nil || got.CI != mode {
					t.Fatalf("CI status %+v, %v", got, err)
				}
			}
			if err == nil {
				err = remote.merge(ctx, got)
			}
			if mode == "success" {
				if err != nil || got.Merged != other || got.RunID != 5 || merges != 1 {
					t.Fatal(got, err, merges)
				}
			} else if err == nil || (mode != "unconfirmed" && merges != 0) {
				t.Fatal("unauthorized merge", merges, err)
			}
			if (mode == "denied" || mode == "redirect") && requests != 1 {
				t.Fatal("retried denied request")
			}
		})
	}
}

func TestPullRequiresBoundDecision(t *testing.T) {
	t.Setenv("SDLC_GITHUB_TOKEN", "synthetic")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	gate := Gate{PolicyPath: filepath.Join(dir, "policy"), Evidence: filepath.Join(dir, "evidence"), Base: strings.Repeat("a", 40), Revision: strings.Repeat("b", 40), RunID: 42, transport: fixtureTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("remote reached without authorization")
		return nil, nil
	})}
	p := Policy{Project: "fixture", Version: 1, Architecture: Architecture{Version: 1, Rules: []Rule{}}, CI: CI{Enabled: true, Workflow: ".github/workflows/check.yml", Digest: strings.Repeat("1", 64), GitHub: &GitHub{Repository: "example/fixture", Branch: "sdlc/task", Job: "verify", Steps: []string{"Check"}}}, Pulls: &PullPolicy{Base: "main", Merge: true}, Keys: map[string]string{"ci": strings.Repeat("2", 64)}}
	pin, err := artifact.Write(gate.PolicyPath, p)
	if err != nil {
		t.Fatal(err)
	}
	gate.Pin = pin
	if _, err = artifact.Write(gate.Evidence, Statement{Policy: pin, Project: p.Project, Risk: "R1", Proof: &proof.Evidence{Base: gate.Base, Revision: gate.Revision}}); err != nil {
		t.Fatal(err)
	}
	if _, err = gate.Pull(t.Context(), "pr-merge", 7, gate.Revision, false); err == nil || !strings.Contains(err.Error(), "missing ci approval") {
		t.Fatal("unsigned evidence reached the wrong gate", err)
	}
	if _, err = gate.Pull(t.Context(), "pr-open", 0, gate.Base, true); err == nil || !strings.Contains(err.Error(), "confirm") {
		t.Fatal("publication accepted wrong confirmation", err)
	}
}
