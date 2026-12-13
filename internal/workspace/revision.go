package workspace

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/pmenglund/sdlc/internal/runner"
)

func Revisions(ctx context.Context, project, base, revision string) error {
	valid := regexp.MustCompile("^(?:[a-f0-9]{40}|[a-f0-9]{64})$")
	if !valid.MatchString(base) || !valid.MatchString(revision) || base == revision {
		return errors.New("provide two distinct full commit IDs")
	}
	head, err := Revision(ctx, project)
	if err != nil || head != revision {
		return errors.New("revision does not match clean checkout HEAD")
	}
	// Disallow annotated tag objects and unrelated histories.
	if actual, err := git(ctx, project, "rev-parse", "--verify", base+"^{commit}"); err != nil || strings.TrimSpace(actual) != base {
		return errors.New("invalid base commit")
	}
	if _, err := git(ctx, project, "merge-base", "--is-ancestor", base, revision); err != nil {
		return errors.New("base must be an ancestor of the candidate")
	}
	return nil
}

// Committed materializes Git blobs without a checkout, filters, hooks or
// export substitutions. The caller supplies an already validated commit ID.
func Committed(ctx context.Context, project, rev, dest string) error {
	tree, err := git(ctx, project, "ls-tree", "-rz", rev)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dest, 0700); err != nil {
		return err
	}
	var objects []string
	var paths []string
	modes := []os.FileMode{}
	for record := range strings.SplitSeq(tree, "\x00") {
		if record == "" {
			continue
		}
		desc, name, _ := strings.Cut(record, "\t")
		fields := strings.Fields(desc)
		if len(fields) != 3 || fields[1] != "blob" || !validPath(name) || len(paths) >= maxEntries {
			return errors.New("unsafe or excessive Git entries")
		}
		mode := os.FileMode(0600)
		if fields[0] == "100755" {
			mode = 0700
		} else if fields[0] != "100644" {
			return errors.New("only regular files supported")
		}
		paths = append(paths, name)
		objects = append(objects, fields[2])
		modes = append(modes, mode)
	}
	remaining := int64(64 << 20)
	for start := 0; start < len(paths); start += 128 {
		end := min(len(paths), start+128)
		opts := runner.Options{Input: strings.Join(objects[start:end], "\n") + "\n", StdoutLimit: 4 << 20}
		out, err := runner.RunWith(ctx, project, "git", opts, "--no-replace-objects", "cat-file", "--batch")
		if err != nil || out.Truncated || *out.ExitCode != 0 {
			return errors.New("cannot read Git objects within 4 MiB batch limit")
		}
		data := out.Stdout
		for i := start; i < end; i++ {
			head, tail, ok := strings.Cut(data, "\n")
			var oid string
			var size int
			n, err := fmt.Sscanf(head, "%s blob %d", &oid, &size)
			if !ok || n != 2 || err != nil || oid != objects[i] || size < 0 || size >= len(tail) || tail[size] != '\n' {
				return errors.New("invalid Git object")
			}
			remaining -= int64(size)
			if remaining < 0 {
				return ErrSize
			}
			path := filepath.Join(dest, paths[i])
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				return err
			}
			if err := os.WriteFile(path, []byte(tail[:size]), modes[i]); err != nil {
				return err
			}
			data = tail[size+1:]
		}
		if data != "" {
			return errors.New("unexpected trailing Git data")
		}
	}
	return nil
}

// Changes includes deletions and both sides of renames.
func Changes(ctx context.Context, root, base, revision string) ([]string, error) {
	out, err := git(ctx, root, "diff", "--no-renames", "--no-ext-diff", "--name-only", "-z", base, revision, "--")
	if err != nil || out == "" {
		return nil, errors.New("no observable changes")
	}
	paths := strings.Split(strings.TrimSuffix(out, "\x00"), "\x00")
	for _, p := range paths {
		if !validPath(p) {
			return nil, errors.New("invalid changed path")
		}
	}
	return paths, nil
}
