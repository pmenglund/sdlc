//go:build darwin || linux

package workflow

import (
	"crypto/sha256"
	jsonv1 "encoding/json"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const maxJournal = 2 << 20

type store struct {
	dir    string
	handle *os.File
	data   journal
}

func privateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("workflow directory must be private (0700) and owned by this user")
	}
	return nil
}

func openStore(root, id, project string, create bool) (*store, error) {
	if !safeName(id) || !filepath.IsAbs(root) {
		return nil, errors.New("provide a safe --id and an absolute --state-dir")
	}
	root = filepath.Clean(root)
	if root == project || strings.HasPrefix(root, project+"/") {
		return nil, errors.New("state directory must be outside the project")
	}
	// Check ancestors before creating anything through a symlink.
	for dir := root; ; dir = filepath.Dir(dir) {
		i, err := os.Lstat(dir)
		if err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		if err == nil && !i.IsDir() {
			return nil, errors.New("state directory cannot contain links or non-directories")
		}
		if dir == "/" {
			break
		}
	}
	if create {
		if err := os.MkdirAll(root, 0700); err != nil {
			return nil, err
		}
	}
	if err := privateDir(root); err != nil {
		return nil, err
	}
	dir := filepath.Join(root, id)
	if dir == project || strings.HasPrefix(project, dir+"/") {
		return nil, errors.New("workflow cannot contain project")
	}
	if create {
		if err := os.Mkdir(dir, 0700); err != nil {
			return nil, fmt.Errorf("create workflow: %w", err)
		}
	}
	if err := privateDir(dir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(dir, os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	return &store{dir: dir, handle: f}, nil
}

func (s *store) lock() error {
	return syscall.Flock(int(s.handle.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}

// All workflows sharing a state root must agree on the number of slots.
// Publish the setting atomically so concurrent first plans cannot disagree.
func (s *store) capacity(limit int, create bool) error {
	root := filepath.Dir(s.dir)
	path := filepath.Join(root, ".capacity")
	want := fmt.Sprintf("%d\n", limit)
	if create {
		f, err := os.CreateTemp(root, ".limit-*")
		if err != nil {
			return err
		}
		defer os.Remove(f.Name())
		_, err = f.WriteString(want)
		if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
			return err
		}
		if err := os.Link(f.Name(), path); err != nil && !os.IsExist(err) {
			return err
		}
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	got, err := io.ReadAll(io.LimitReader(f, 4))
	if err != nil || string(got) != want {
		return errors.New("--max-concurrent must match the first plan in this state directory")
	}
	return nil
}

func (s *store) slot(limit int) (*os.File, error) {
	if err := s.capacity(limit, false); err != nil {
		return nil, err
	}
	for i := range limit {
		path := filepath.Join(filepath.Dir(s.dir), fmt.Sprintf(".slot-%d", i))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
		if err != nil {
			return nil, err
		}
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return f, nil
		}
		f.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
	}
	return nil, errors.New("all execution slots busy, retry later")
}

func (s *store) load(project string) (*Snapshot, error) {
	f, err := os.OpenFile(filepath.Join(s.dir, "journal.json"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("expected a regular workflow journal")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxJournal+1))
	if err != nil {
		return nil, err
	}
	var saved struct {
		Data   journal `json:"data"`
		Digest string  `json:"digest"`
	}
	if len(data) > maxJournal || json.Unmarshal(data, &saved, json.RejectUnknownMembers(true), jsonv1.FormatDurationAsNano(true)) != nil {
		return nil, errors.New("malformed or oversized workflow journal")
	}
	raw, err := json.Marshal(saved.Data, jsonv1.FormatDurationAsNano(true))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != saved.Digest {
		return nil, errors.New("workflow journal checksum mismatch")
	}
	p := saved.Data.Plan
	if p.ID != filepath.Base(s.dir) || p.Workspace != filepath.Join(s.dir, "candidate") || p.Project != project {
		return nil, errors.New("workflow identity or project mismatch")
	}
	s.data = saved.Data
	return s.data.replay()
}

// Replace a single bounded document. A completion and its transition must
// never become visible separately. The digest detects corruption, not forgery.
func (s *store) save() (*Snapshot, error) {
	view, err := s.data.replay()
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(s.data, jsonv1.FormatDurationAsNano(true))
	if err != nil {
		return nil, err
	}
	data := fmt.Appendf(nil, `{"digest":"%x","data":%s}`, sha256.Sum256(raw), raw)
	if len(data) > maxJournal {
		return nil, errors.New("workflow history limit exceeded")
	}
	f, err := os.CreateTemp(s.dir, ".journal-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), filepath.Join(s.dir, "journal.json")); err != nil {
		return nil, err
	}
	if err = s.handle.Sync(); err != nil {
		return nil, err
	}
	return view, nil
}

func (s *store) record(e Event) (*Snapshot, error) {
	e.At = time.Now().UTC()
	s.data.Events = append(s.data.Events, e)
	return s.save()
}
