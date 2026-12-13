// Package artifact handles small, explicitly supplied operator artifacts.
package artifact

import (
	"crypto/sha256"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

const Limit = 1 << 20

func Digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Require an absolute location in a private directory outside the checkout.
func external(path string) error {
	root, err := os.Getwd()
	if err != nil {
		return err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	parent := filepath.Dir(path)
	dir, err := filepath.EvalSymlinks(parent)
	if err != nil || !filepath.IsAbs(path) || filepath.Clean(path) != path || parent != dir || dir == root || strings.HasPrefix(dir, root+"/") {
		return errors.New("use an absolute external artifact path without links")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("artifact directory must be private (0700) and owned by this user")
	}
	return nil
}

func Read(path string) ([]byte, error) { return read(path, false) }

// ReadSecret also checks the opened inode. A private directory alone cannot
// protect a key that another user owns or can access through a hard link.
func ReadSecret(path string) ([]byte, error) { return read(path, true) }

func read(path string, secret bool) ([]byte, error) {
	if err := external(path); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	i, err := f.Stat()
	if err != nil || !i.Mode().IsRegular() {
		return nil, errors.New("regular artifact required")
	}
	if secret {
		stat := i.Sys().(*syscall.Stat_t)
		if stat.Uid != uint32(os.Geteuid()) || stat.Nlink != 1 || i.Mode().Perm()&0177 != 0 {
			return nil, errors.New("signing key must be private, owned by this user and have exactly one link")
		}
	}
	b, err := io.ReadAll(io.LimitReader(f, Limit+1))
	if err != nil || len(b) == 0 || len(b) > Limit {
		return nil, errors.New("empty, unreadable or oversized artifact")
	}
	return b, nil
}

func Load(path string, dst any) (string, error) {
	b, err := Read(path)
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(b, dst, json.RejectUnknownMembers(true)); err != nil {
		return "", errors.New("invalid artifact JSON or unknown fields")
	}
	return Digest(b), nil
}

// Publish once. Never overwrite an existing approval, suite or measurement.
func Write(path string, value any) (string, error) {
	if err := external(path); err != nil {
		return "", err
	}
	b, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	if len(b) > Limit {
		return "", errors.New("artifact exceeds 1 MiB")
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".artifact-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return "", err
	}
	if err := os.Link(f.Name(), path); err != nil {
		return "", err
	}
	return Digest(b), nil
}
