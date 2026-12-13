package governance

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

// GitHub is an optional additional live requirement on protected CI. It
// supplements the CI issuer's signed decision and never replaces it.
type GitHub struct {
	Branch     string   `json:"branch,omitempty"`
	Repository string   `json:"repository"`
	Job        string   `json:"job"`
	Steps      []string `json:"steps"`
}

func (gh GitHub) validate() error {
	if !regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9_][A-Za-z0-9_.-]*$`).MatchString(gh.Repository) || gh.Job == "" || len(gh.Steps) == 0 || len(gh.Steps) > 64 {
		return errors.New("invalid GitHub repository, job or steps")
	}
	if gh.Branch != "" && (!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,254}$`).MatchString(gh.Branch) || strings.Contains(gh.Branch, "..")) {
		return errors.New("invalid protected branch")
	}
	seen := map[string]bool{}
	for _, name := range gh.Steps {
		if name == "" || seen[name] {
			return errors.New("empty or duplicate required CI step")
		}
		seen[name] = true
	}
	return nil
}

func (gh GitHub) check(ctx context.Context, transport http.RoundTripper, workflow, revision string, id int64) error {
	if err := gh.validate(); err != nil {
		return err
	}
	if id <= 0 {
		return errors.New("supply the protected GitHub Actions --run-id")
	}
	client := http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, target any) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+gh.Repository+"/actions/"+path, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if token := os.Getenv("SDLC_GITHUB_TOKEN"); token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return errors.New("protected GitHub check unavailable")
		}
		defer resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("GitHub check returned HTTP %d", resp.StatusCode)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
		if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, target) != nil {
			return errors.New("invalid or oversized GitHub response")
		}
		return nil
	}
	type result struct {
		Name       string `json:"name"`
		Status     string `json:"status"`
		Conclusion string `json:"conclusion"`
	}
	var run struct {
		result
		ID       int64  `json:"id"`
		Event    string `json:"event"`
		Path     string `json:"path"`
		Head     string `json:"head_sha"`
		Workflow int64  `json:"workflow_id"`
		Branch   string `json:"head_branch"`
		Source   struct {
			Name string `json:"full_name"`
		} `json:"head_repository"`
	}
	url := fmt.Sprintf("runs/%d", id)
	if err := get(url, &run); err != nil {
		return err
	}
	passed := func(r result) bool { return r.Status == "completed" && r.Conclusion == "success" }
	if run.ID != id || run.Workflow <= 0 || run.Path != workflow || run.Head != revision || run.Event != "push" || !passed(run.result) {
		return errors.New("expected successful push run for the exact workflow and revision")
	}
	if gh.Branch != "" && (run.Branch != gh.Branch || !strings.EqualFold(run.Source.Name, gh.Repository)) {
		return errors.New("unexpected GitHub source repository or branch")
	}
	var active struct {
		State string `json:"state"`
		Path  string `json:"path"`
	}
	if err := get(fmt.Sprintf("workflows/%d", run.Workflow), &active); err != nil {
		return err
	}
	if active.State != "active" || active.Path != workflow {
		return errors.New("required GitHub workflow is not active")
	}
	var page struct {
		Count int `json:"total_count"`
		Jobs  []struct {
			result
			Steps []result `json:"steps"`
			Head  string   `json:"head_sha"`
		} `json:"jobs"`
	}
	if err := get(url+"/jobs?filter=latest&per_page=100", &page); err != nil {
		return err
	}
	if page.Count != len(page.Jobs) {
		return errors.New("incomplete job list")
	}
	matches := 0
	for _, j := range page.Jobs {
		if !strings.EqualFold(j.Name, gh.Job) {
			continue
		}
		matches++
		if j.Name != gh.Job || j.Head != revision || !passed(j.result) {
			return errors.New("required job failed or used another revision")
		}
		for _, required := range gh.Steps {
			count := 0
			for _, step := range j.Steps {
				if strings.EqualFold(required, step.Name) {
					if step.Name != required || !passed(step) {
						return errors.New("required CI step skipped or failed")
					}
					count++
				}
			}
			if count != 1 {
				return errors.New("missing or ambiguous required CI step")
			}
		}
	}
	if matches != 1 {
		return errors.New("missing or ambiguous required CI job")
	}
	return nil
}
