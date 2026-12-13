package runner

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"regexp"
)

// PublishBranch uses a fresh bare repository so the token is never available
// to source-repository hooks or credential helpers. A missing-ref lease
// prevents replacing even a concurrently created fast-forwardable branch.
func PublishBranch(ctx context.Context, repo, branch, head string) error {
	token := os.Getenv("SDLC_GITHUB_TOKEN")
	if token == "" || !regexp.MustCompile("^[A-Za-z0-9_-]+/[A-Za-z0-9_][A-Za-z0-9_.-]*$").MatchString(repo) ||
		!regexp.MustCompile("^sdlc/[A-Za-z0-9][A-Za-z0-9_-]{0,62}$").MatchString(branch) || !regexp.MustCompile("^[a-f0-9]{40}$").MatchString(head) {
		return errors.New("invalid publication credentials or destination")
	}
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	bare, err := os.MkdirTemp("", "sdlc-publish-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(bare)
	for _, args := range [][]string{{"init", "--bare", "--template="}, {"fetch", "--no-tags", "--no-write-fetch-head", root, head}} {
		res, err := Run(ctx, bare, "git", args...)
		if err != nil || res.ExitCode == nil || *res.ExitCode != 0 {
			return errors.New("cannot stage the reviewed commit in an isolated bare repository")
		}
	}
	auth := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:"+token))
	ref := "refs/heads/" + branch
	res, err := RunWith(ctx, bare, "git", Options{gitAuth: auth}, "push", "--force-with-lease="+ref+":", "https://github.com/"+repo+".git", head+":"+ref)
	if err != nil || res.ExitCode == nil || *res.ExitCode != 0 {
		return errors.New("new branch upload unconfirmed, reconcile the remote before retrying")
	}
	return nil
}
