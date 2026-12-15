//go:build darwin || linux

// Package skills installs the authoring guidance shipped with sdlc.
package skills

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"golang.org/x/sys/unix"
)

//go:embed bundle/sdlc-*/SKILL.md bundle/sdlc-*/agents/openai.yaml bundle/sdlc-*/assets/*.md
var bundle embed.FS

const directory = ".agents/skills/"

type Result struct {
	Created, Updated int
	Preserved        []string
}

type change struct {
	name   string
	data   []byte
	before string // Empty for a new file.
	mode   uint32
}

// Apply fills gaps. Only an explicit update may replace a known stock file.
func Apply(ctx context.Context, root string, update bool) (Result, error) {
	return apply(ctx, root, bundle, update)
}

func apply(ctx context.Context, root string, source fs.FS, update bool) (Result, error) {
	var result Result
	fd, err := unix.Open(root, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return result, err
	}
	defer unix.Close(fd)
	// Serialize cooperating installers without leaving a lock file in Git.
	if err := unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return result, fmt.Errorf("lock project for skill installation: %w", err)
	}

	// Check every destination before creating anything. Repository files
	// never choose a path, even on an upgrade.
	var changes []change
	missing := 0
	for _, name := range slices.Sorted(maps.Keys(stock)) {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		data, err := fs.ReadFile(source, "bundle/"+name)
		if err != nil {
			return result, err
		}
		c := change{name: directory + name, data: data}
		parent, err := openParent(fd, c.name, false)
		if err == nil {
			c.before, c.mode, err = inspect(parent, path.Base(c.name))
			unix.Close(parent)
		}
		switch {
		case errors.Is(err, unix.ENOENT):
			missing++
			c.mode = 0644
		case err != nil:
			return result, fmt.Errorf("inspect %s: %w", c.name, err)
		case c.before == digest(data):
			continue
		case !update || !slices.Contains(stock[name], c.before):
			result.Preserved = append(result.Preserved, c.name)
			continue
		}
		changes = append(changes, c)
	}
	if update && missing == len(stock) {
		return result, errors.New("no repository skills found, run sdlc skills install")
	}

	for _, c := range changes {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := publish(fd, c); err != nil {
			return result, fmt.Errorf("write %s: %w", c.name, err)
		}
		if c.before == "" {
			result.Created++
		} else {
			result.Updated++
		}
	}
	return result, nil
}

// Open each component relative to a pinned directory. O_NOFOLLOW on just
// the final name would still allow linked .agents, assets or other parents.
func openParent(root int, name string, create bool) (int, error) {
	dir := root
	for component := range strings.SplitSeq(path.Dir(name), "/") {
		flags := unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
		next, err := unix.Openat(dir, component, flags, 0)
		if create && errors.Is(err, unix.ENOENT) {
			err = unix.Mkdirat(dir, component, 0755)
			if err == nil || errors.Is(err, unix.EEXIST) {
				next, err = unix.Openat(dir, component, flags, 0)
			}
		}
		if dir != root {
			unix.Close(dir)
		}
		if err != nil {
			return -1, err
		}
		dir = next
	}
	return dir, nil
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

const maxSize = 64 << 10

func inspect(dir int, name string) (string, uint32, error) {
	var st unix.Stat_t
	if err := unix.Fstatat(dir, name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return "", 0, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
		return "", 0, errors.New("expected a regular file with no links")
	}
	fd, err := unix.Openat(dir, name, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return "", 0, err
	}
	file := os.NewFile(uintptr(fd), name)
	defer file.Close()
	if err := unix.Fstat(fd, &st); err != nil {
		return "", 0, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 {
		return "", 0, errors.New("file changed during inspection")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxSize+1))
	if err != nil {
		return "", 0, err
	}
	if len(data) > maxSize {
		return "oversized", 0, nil // Always preserve large local files.
	}
	return digest(data), uint32(st.Mode) & 0777, nil
}

// Publish complete files one at a time. A retry recognizes completed writes.
// Never truncate a checkout file or replace a concurrent creation.
func publish(root int, c change) (err error) {
	dir, err := openParent(root, c.name, c.before == "")
	if err != nil {
		return err
	}
	defer unix.Close(dir)
	tmp := ".sdlc-" + rand.Text()
	fd, err := unix.Openat(dir, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_NOFOLLOW, c.mode)
	if err != nil {
		return err
	}
	defer func() {
		if tmp != "" {
			err = errors.Join(err, unix.Unlinkat(dir, tmp, 0))
		}
	}()
	f := os.NewFile(uintptr(fd), tmp)
	_, err = f.Write(c.data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	name := path.Base(c.name)
	if c.before == "" {
		err = renameExclusive(dir, tmp, name)
	} else {
		current, mode, checkErr := inspect(dir, name)
		if checkErr != nil {
			return checkErr
		}
		if current != c.before || mode != c.mode {
			return errors.New("file changed during update, retry after reviewing it")
		}
		err = unix.Renameat(dir, tmp, dir, name)
	}
	if err == nil {
		tmp = ""
	}
	return err
}
