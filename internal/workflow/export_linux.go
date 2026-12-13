package workflow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/pmenglund/sdlc/internal/proof"
	"github.com/pmenglund/sdlc/internal/workspace"
	"golang.org/x/sys/unix"
)

// Export publishes a review copy, never an approval or an edit to the checkout.
func (e Engine) Export(ctx context.Context, id, out string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	s, err := openStore(e.Root, id, e.Project, false)
	if err != nil {
		return "", err
	}
	defer s.handle.Close()
	if err := s.lock(); err != nil {
		return "", err
	}
	w, err := s.load(e.Project)
	if err != nil {
		return "", err
	}
	verifier, err := proof.VerifierDigest()
	if err != nil || verifier != w.Verifier || w.State != AwaitingApproval {
		return "", errors.New("export requires a pending verified candidate and the original verifier")
	}
	parent := filepath.Dir(out)
	real, err := filepath.EvalSymlinks(parent)
	if err != nil || parent != real || !filepath.IsAbs(out) || filepath.Clean(out) != out || strings.HasPrefix(out, e.Project+"/") || strings.HasPrefix(out, filepath.Clean(e.Root)+"/") {
		return "", errors.New("use an absolute destination outside the project and workflow state without links")
	}
	if err := privateDir(parent); err != nil {
		return "", err
	}
	base := filepath.Join(s.dir, "source")
	if err := guard(ctx, base, w); err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp(parent, ".export-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	digest, err := workspace.Assemble(ctx, base, w.Workspace, tmp, w.Options.MaxBytes)
	if err != nil || digest != w.Candidate {
		return "", errors.New("cannot reconstruct verified candidate")
	}
	tree, err := workspace.Digest(ctx, tmp, w.Options.MaxBytes)
	if err != nil {
		return "", err
	}
	if w.Options.Suite != "" {
		// The last effect before review must reproduce this assembled tree.
		n := len(w.Events)
		if n < 2 || w.Events[n-2].Independent == nil || w.Events[n-2].Independent.Source != tree {
			return "", errors.New("candidate differs from independently tested source")
		}
	}
	if err := guard(ctx, base, w); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := unix.Renameat2(unix.AT_FDCWD, tmp, unix.AT_FDCWD, out, unix.RENAME_NOREPLACE); err != nil {
		return "", err
	}
	return tree, nil
}
