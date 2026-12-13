package governance

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/pmenglund/sdlc/internal/runner"
)

type PullPolicy struct {
	Base  string `json:"base_branch"`
	Merge bool   `json:"allow_merge"`
}

type PullResult struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Head   string `json:"head"`
	Base   string `json:"base"`
	CI     string `json:"ci"`
	RunID  int64  `json:"run_id,omitempty"`
	Merged string `json:"merged_sha,omitempty"`
}

type pullRef struct {
	Ref  string `json:"ref"`
	SHA  string `json:"sha"`
	Repo struct {
		Name string `json:"full_name"`
	} `json:"repo"`
}
type pull struct {
	Number     int     `json:"number"`
	State      string  `json:"state"`
	Draft      *bool   `json:"draft"`
	Head       pullRef `json:"head"`
	Base       pullRef `json:"base"`
	Mergeable  *bool   `json:"mergeable"`
	MergeState string  `json:"mergeable_state"`
}

type remote struct {
	gh                           GitHub
	transport                    http.RoundTripper
	target, base, head, workflow string
}

var branchName = regexp.MustCompile("^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$")
var commitID = regexp.MustCompile("^[a-f0-9]{40}$")

func (g Gate) remote(p Policy) (remote, error) {
	gh := p.CI.GitHub
	if p.Pulls == nil || gh == nil || !branchName.MatchString(p.Pulls.Base) || !strings.HasPrefix(gh.Branch, "sdlc/") || !branchName.MatchString(strings.TrimPrefix(gh.Branch, "sdlc/")) ||
		!commitID.MatchString(g.Revision) || !commitID.MatchString(g.Base) || g.Base == g.Revision || os.Getenv("SDLC_GITHUB_TOKEN") == "" {
		return remote{}, errors.New("require a pinned pull request policy, sdlc/task branch, exact commits and a dedicated GitHub token")
	}
	return remote{*gh, g.transport, p.Pulls.Base, g.Base, g.Revision, p.CI.Workflow}, nil
}

func (r remote) get(ctx context.Context, path string, out any) error {
	return r.gh.request(ctx, r.transport, "GET", path, nil, out)
}

func (r remote) branch(ctx context.Context, name string) (string, bool, error) {
	var b struct {
		Name      string `json:"name"`
		Protected bool   `json:"protected"`
		Commit    struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	if err := r.get(ctx, "branches/"+url.PathEscape(name), &b); err != nil {
		return "", false, err
	}
	if b.Name != name || !commitID.MatchString(b.Commit.SHA) {
		return "", false, errors.New("invalid GitHub branch response")
	}
	return b.Commit.SHA, b.Protected, nil
}

func (r remote) checkBase(ctx context.Context) error {
	sha, protected, err := r.branch(ctx, r.target)
	if err != nil {
		return err
	}
	if !protected || sha != r.base {
		return errors.New("base branch unprotected or no longer at the approved revision")
	}
	return nil
}

func (r remote) validate(p pull, number int) (*PullResult, error) {
	if number < 1 || p.Number != number || p.State != "open" || p.Draft == nil || *p.Draft ||
		p.Head.SHA != r.head || p.Head.Ref != r.gh.Branch || p.Base.SHA != r.base || p.Base.Ref != r.target ||
		!strings.EqualFold(p.Head.Repo.Name, r.gh.Repository) || !strings.EqualFold(p.Base.Repo.Name, r.gh.Repository) {
		return nil, errors.New("expected an open, non-draft pull request on the exact approved repository, branches and commits")
	}
	return &PullResult{Number: number, URL: fmt.Sprintf("https://github.com/%s/pull/%d", r.gh.Repository, number), Head: r.head, Base: r.base, CI: "unobserved"}, nil
}

// open creates a new branch once. Reuse only an exact existing branch and PR.
func (r remote) open(ctx context.Context, upload bool) (*PullResult, error) {
	if err := r.checkBase(ctx); err != nil {
		return nil, err
	}
	sha, _, err := r.branch(ctx, r.gh.Branch)
	if errors.Is(err, errNotFound) {
		if upload {
			err = runner.PublishBranch(ctx, r.gh.Repository, r.gh.Branch, r.head)
		} else {
			var created struct {
				Ref    string `json:"ref"`
				Object struct {
					SHA string `json:"sha"`
				} `json:"object"`
			}
			ref := "refs/heads/" + r.gh.Branch
			err = r.gh.request(ctx, r.transport, "POST", "git/refs", map[string]string{"ref": ref, "sha": r.head}, &created)
			if err == nil && (created.Ref != ref || created.Object.SHA != r.head) {
				return nil, errors.New("unexpected created branch, reconcile before retrying")
			}
		}
		if err == nil {
			sha, _, err = r.branch(ctx, r.gh.Branch)
		}
	}
	if err != nil {
		return nil, err
	}
	if sha != r.head {
		return nil, errors.New("candidate branch already exists at a different revision")
	}
	owner, _, _ := strings.Cut(r.gh.Repository, "/")
	query := url.Values{"head": {owner + ":" + r.gh.Branch}, "base": {r.target}, "state": {"open"}, "per_page": {"2"}}
	var existing []pull
	if err := r.get(ctx, "pulls?"+query.Encode(), &existing); err != nil {
		return nil, err
	}
	if len(existing) == 1 {
		return r.validate(existing[0], existing[0].Number)
	}
	if existing == nil || len(existing) > 1 {
		return nil, errors.New("ambiguous existing pull request")
	}
	var created pull
	req := map[string]string{"head": r.gh.Branch, "base": r.target, "title": "Review " + r.gh.Branch, "body": "Candidate commit `" + r.head + "`. Independent approval is required before merging."}
	if err := r.gh.request(ctx, r.transport, "POST", "pulls", req, &created); err != nil {
		return nil, err
	}
	return r.validate(created, created.Number)
}

// observe identifies the latest push run for this branch and head. Only
// successful runs that also pass the job and exact step checks qualify.
func (r remote) observe(ctx context.Context, number int) (*PullResult, error) {
	if number <= 0 {
		return nil, errors.New("supply a positive --number")
	}
	var pr pull
	if err := r.get(ctx, fmt.Sprintf("pulls/%d", number), &pr); err != nil {
		return nil, err
	}
	result, err := r.validate(pr, number)
	if err != nil {
		return nil, err
	}
	if err := r.checkBase(ctx); err != nil {
		return nil, err
	}
	var page struct {
		Count int `json:"total_count"`
		Runs  []struct {
			Path       string `json:"path"`
			ID         int64  `json:"id"`
			Number     int64  `json:"run_number"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"workflow_runs"`
	}
	q := url.Values{"event": {"push"}, "branch": {r.gh.Branch}, "head_sha": {r.head}, "per_page": {"100"}}
	if err := r.get(ctx, "actions/runs?"+q.Encode(), &page); err != nil {
		return nil, err
	}
	if page.Runs == nil || page.Count != len(page.Runs) {
		return nil, errors.New("incomplete GitHub run list")
	}
	result.CI = "pending"
	var latest int64
	for _, run := range page.Runs {
		if run.Path != r.workflow || run.Number < latest {
			continue
		}
		if run.Number <= 0 || run.ID <= 0 || run.Number == latest {
			return nil, errors.New("ambiguous workflow run")
		}
		latest, result.RunID = run.Number, run.ID
		result.CI = "pending"
		if run.Status == "completed" {
			result.CI = "failed"
			if run.Conclusion == "success" {
				result.CI = "passed"
			}
		}
	}
	if result.CI == "passed" {
		if err := r.gh.check(ctx, r.transport, r.workflow, r.head, result.RunID); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (r remote) merge(ctx context.Context, result *PullResult) error {
	if result.CI != "passed" || result.RunID <= 0 {
		return errors.New("protected CI has not passed")
	}
	var protection struct {
		Strict   bool     `json:"strict"`
		Contexts []string `json:"contexts"`
	}
	if err := r.get(ctx, "branches/"+r.target+"/protection/required_status_checks", &protection); err != nil {
		return err
	}
	if !protection.Strict || !slices.Contains(protection.Contexts, r.gh.Job) {
		return errors.New("require strict up-to-date protection with the approved CI job")
	}
	path := fmt.Sprintf("pulls/%d", result.Number)
	var pr pull
	if err := r.get(ctx, path, &pr); err != nil {
		return err
	}
	if _, err := r.validate(pr, result.Number); err != nil {
		return err
	}
	if pr.Mergeable == nil || !*pr.Mergeable || pr.MergeState != "clean" {
		return errors.New("GitHub has not confirmed clean mergeability")
	}
	if err := r.checkBase(ctx); err != nil {
		return err
	}
	var receipt struct {
		Merged bool   `json:"merged"`
		SHA    string `json:"sha"`
	}
	err := r.gh.request(ctx, r.transport, "PUT", path+"/merge", map[string]string{"sha": r.head, "merge_method": "merge"}, &receipt)
	if err != nil {
		return err
	}
	if !receipt.Merged || !commitID.MatchString(receipt.SHA) {
		return errors.New("merge not confirmed, reconcile the remote before retrying")
	}
	result.Merged = receipt.SHA
	return nil
}

// Pull requires a pinned external policy for every operation. Only merge
// uses the full signed decision and it always reproduces the local proof.
func (g Gate) Pull(ctx context.Context, action string, number int, confirm string, upload bool) (*PullResult, error) {
	p, err := g.policy()
	if err != nil {
		return nil, err
	}
	r, err := g.remote(p)
	if err != nil {
		return nil, err
	}
	switch action {
	case "pr-open":
		if confirm != g.Revision {
			return nil, errors.New("confirm the exact revision with --confirm")
		}
		if _, err := g.measure(ctx, p); err != nil {
			return nil, err
		}
		parents, err := runner.Run(ctx, ".", "git", "--no-replace-objects", "rev-list", "--parents", "-1", g.Revision)
		if err != nil || parents.ExitCode == nil || *parents.ExitCode != 0 || parents.Truncated || strings.TrimSpace(parents.Stdout) != g.Revision+" "+g.Base {
			return nil, errors.New("publish only one reviewed commit directly on the approved base")
		}
		return r.open(ctx, upload)
	case "pr-status":
		return r.observe(ctx, number)
	case "pr-merge":
		if !p.Pulls.Merge || confirm != g.Revision || number <= 0 || g.RunID <= 0 {
			return nil, errors.New("a hosted merge requires explicit policy, PR number, exact confirmation and run ID")
		}
		if _, err := g.Decide(ctx, false); err != nil {
			return nil, err
		}
		result, err := r.observe(ctx, number)
		if err != nil {
			return nil, err
		}
		if result.RunID != g.RunID {
			return nil, errors.New("protected CI run superseded")
		}
		if err := r.merge(ctx, result); err != nil {
			return nil, err
		}
		return result, nil
	}
	return nil, errors.New("unknown pull request operation")
}
