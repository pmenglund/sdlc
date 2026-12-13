package governance

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fixtureTransport func(*http.Request) (*http.Response, error)

func (f fixtureTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestProtectedActions(t *testing.T) {
	t.Setenv("SDLC_GITHUB_TOKEN", "")
	const path = ".github/workflows/verify.yml"
	gh := GitHub{Repository: "fixture/project", Job: "go", Branch: "main", Steps: []string{"Verify"}}
	for _, found := range []string{"ok", "disabled", "wrong revision", "skipped", "missing", "denied", "other branch", "fork"} {
		t.Run(found, func(t *testing.T) {
			count := 0
			client := fixtureTransport(func(req *http.Request) (*http.Response, error) {
				count++
				if req.URL.Host != "api.github.com" || req.URL.Scheme != "https" {
					t.Fatal("unexpected service")
				}
				root := "/repos/fixture/project/actions/"
				var data string
				code := 200
				switch req.URL.Path {
				case root + "runs/45":
					data = `{"id":45,"workflow_id":8,"head_branch":"main","head_repository":{"full_name":"fixture/project"},"head_sha":"abc","event":"push","path":".github/workflows/verify.yml","status":"completed","conclusion":"success"}`
					if found == "wrong revision" {
						data = strings.Replace(data, "abc", "other", 1)
					}
					if found == "other branch" {
						data = strings.Replace(data, "main", "test", 1)
					}
					if found == "fork" {
						data = strings.Replace(data, "fixture/project", "other/project", 1)
					}
					if found == "denied" {
						code = 403
					}
				case root + "workflows/8":
					data = `{"path":".github/workflows/verify.yml","state":"active"}`
					if found == "disabled" {
						data = strings.Replace(data, "active", "disabled_manually", 1)
					}
				case root + "runs/45/jobs":
					data = `{"total_count":1,"jobs":[{"name":"go","head_sha":"abc","status":"completed","conclusion":"success","steps":[{"name":"Verify","status":"completed","conclusion":"success"}]}]}`
					if found == "skipped" {
						data = strings.ReplaceAll(data, `"Verify","status":"completed","conclusion":"success"`, `"Verify","status":"completed","conclusion":"skipped"`)
					}
					if found == "missing" {
						data = strings.Replace(data, "Verify", "Other", 1)
					}
				default:
					return nil, fmt.Errorf("unknown path")
				}
				return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(data))}, nil
			})
			err := gh.check(t.Context(), client, path, "abc", 45)
			if (err == nil) != (found == "ok") || found == "denied" && count != 1 {
				t.Fatalf("%v, %d calls", err, count)
			}
		})
	}
}
