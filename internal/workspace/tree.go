// Package workspace materializes bounded Linux source snapshots. Copies reduce
// accidental writes. Same-user processes still require external isolation.
package workspace

import (
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/pmenglund/sdlc/internal/runner"
)

const maxEntries = 20000

var ErrSize = errors.New("workspace exceeds configured size or entry limit")

func git(ctx context.Context, root string, args ...string) (string, error) {
	opts := runner.Options{StdoutLimit: 4 << 20}
	args = append([]string{"--no-replace-objects", "-c", "core.fsmonitor=false"}, args...)
	r, err := runner.RunWith(ctx, root, "git", opts, args...)
	if err != nil {
		return "", err
	}
	if *r.ExitCode != 0 || r.Truncated {
		return "", errors.New("Git command failed or exceeded output limit")
	}
	return r.Stdout, nil
}

func Revision(ctx context.Context, root string) (string, error) {
	prefix, err := git(ctx, root, "rev-parse", "--show-prefix")
	if err != nil || strings.TrimSpace(prefix) != "" {
		return "", errors.New("workflow requires the Git repository root")
	}
	status, err := git(ctx, root, "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil || status != "" {
		return "", errors.New("workflow requires a clean Git checkout")
	}
	revision, err := git(ctx, root, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(revision), nil
}

// Snapshot copies only committed regular blobs. Checking each Git object ID
// catches ignored local edits, checkout filters, and changes during the copy.
func Snapshot(ctx context.Context, root, revision, dest string, limit int64) error {
	listing, err := git(ctx, root, "ls-tree", "-rz", revision)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	count := 0
	for line := range strings.SplitSeq(listing, "\x00") {
		if line == "" {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		count++
		if count > maxEntries {
			return ErrSize
		}
		head, path, _ := strings.Cut(line, "\t")
		fields := strings.Fields(head)
		if len(fields) != 3 || fields[1] != "blob" || (fields[0] != "100644" && fields[0] != "100755") ||
			!validPath(path) {
			return errors.New("snapshot requires regular tracked files with safe paths")
		}
		file := filepath.Join(root, path)
		info, err := os.Lstat(file)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("invalid source file")
		}
		if info.Size() > limit {
			return ErrSize
		}
		limit -= info.Size()
		var blob hash.Hash
		// SHA-1 is used only to identify blobs in SHA-1 Git repositories.
		if len(fields[2]) == 40 {
			blob = sha1.New()
		} else {
			blob = sha256.New()
		}
		fmt.Fprintf(blob, "blob %d\x00", info.Size())
		mode := fs.FileMode(0600)
		if fields[0] == "100755" {
			mode = 0700
		}
		if err := copyFile(file, filepath.Join(dest, path), mode, info.Size(), blob); err != nil {
			return err
		}
		if fmt.Sprintf("%x", blob.Sum(nil)) != fields[2] {
			return errors.New("checkout bytes differ from Git revision")
		}
	}
	return nil
}

func validPath(path string) bool {
	return filepath.IsLocal(path) && path != "." && filepath.Clean(path) == path && utf8.ValidString(path) &&
		!strings.Contains("/"+path+"/", "/.git/")
}

func copyFile(src, dst string, mode fs.FileMode, size int64, h hash.Hash) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	var out io.Writer = h
	var file *os.File
	if dst != "" {
		if err := os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return err
		}
		file, err = os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		out = io.MultiWriter(h, file)
	}
	n, err := io.Copy(out, io.LimitReader(in, size+1))
	if file != nil {
		err = errors.Join(err, file.Close())
	}
	if err != nil {
		return err
	}
	if n != size {
		return errors.New("file changed during snapshot")
	}
	return nil
}

func restricted(path string) bool {
	top, _, _ := strings.Cut(path, "/")
	switch top {
	case ".sdlc", ".github", ".codex", ".agents", "acceptance", "e2e":
		return true
	}
	return false
}

// scan hashes regular files in deterministic order and optionally copies
// selected files to an empty or disjoint tree. Never follow repository links.
func scan(ctx context.Context, root, dest string, limit int64, selectFile func(string) (bool, error)) (string, error) {
	sum := sha256.New()
	count := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			if !d.IsDir() {
				return errors.New("invalid workspace root")
			}
			return nil
		}
		count++
		if count > maxEntries {
			return ErrSize
		}
		name, err := filepath.Rel(root, path)
		if err != nil || !validPath(name) {
			return errors.New("unsafe workspace path")
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("non-regular workspace entry")
		}
		if info.Size() > limit {
			return ErrSize
		}
		limit -= info.Size()
		target := ""
		if selectFile != nil {
			include, err := selectFile(name)
			if err != nil {
				return err
			}
			if !include {
				return nil
			}
		}
		if dest != "" {
			target = filepath.Join(dest, name)
		}
		mode := fs.FileMode(0600)
		if info.Mode()&0111 != 0 {
			mode = 0700
		}
		fmt.Fprintf(sum, "%q %o %d\n", name, mode, info.Size())
		if err := copyFile(path, target, mode, info.Size(), sum); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sum.Sum(nil)), nil
}

func Digest(ctx context.Context, root string, limit int64) (string, error) {
	return scan(ctx, root, "", limit, nil)
}

func Candidate(ctx context.Context, base, dest string, limit int64) (string, error) {
	if err := os.Mkdir(dest, 0700); err != nil {
		return "", err
	}
	return scan(ctx, base, dest, limit, func(path string) (bool, error) {
		return !restricted(path) && !strings.HasSuffix(path, "_test.go"), nil
	})
}

// Assemble overlays the unchanged original tests and policy on a separate
// copy. Newly written unit tests may add coverage but cannot replace originals.
func Assemble(ctx context.Context, base, candidate, dest string, limit int64) (string, error) {
	_, err := scan(ctx, base, dest, limit, func(name string) (bool, error) {
		return restricted(name) || strings.HasSuffix(name, "_test.go"), nil
	})
	if err != nil {
		return "", err
	}
	return scan(ctx, candidate, dest, limit, func(name string) (bool, error) {
		if restricted(name) {
			return false, errors.New("protected path in candidate")
		}
		if strings.HasSuffix(name, "_test.go") {
			if _, err := os.Lstat(filepath.Join(base, name)); !os.IsNotExist(err) {
				return false, errors.New("candidate attempted to replace original test")
			}
		}
		return true, nil
	})
}

func Intent(base, path string) (string, error) {
	if !validPath(path) {
		return "", errors.New("invalid intent path")
	}
	file := filepath.Join(base, path)
	i, err := os.Lstat(file)
	if err != nil || !i.Mode().IsRegular() || i.Size() > 32768 {
		return "", errors.New("intent must be a tracked regular file of at most 32 KiB")
	}
	b, err := os.ReadFile(file)
	if err != nil || !utf8.Valid(b) || strings.TrimSpace(string(b)) == "" {
		return "", errors.New("intent must contain UTF-8 text")
	}
	return string(b), nil
}
