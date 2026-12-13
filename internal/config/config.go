//go:build darwin || linux

// Package config owns the v1 project policy and its non-negotiable check order.
package config

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"

	"golang.org/x/sys/unix"
)

const (
	dir      = ".sdlc"
	file     = "config.json"
	Path     = dir + "/" + file
	maxBytes = 16 << 10
)

type Config struct {
	Version        int      `json:"version"`
	Required       []string `json:"required"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

func defaults() Config {
	return Config{1, []string{"formatting", "build", "vet", "unit"}, 120}
}

func parse(b []byte) (Config, error) {
	var c Config
	if len(b) > maxBytes {
		return Config{}, errors.New("configuration exceeds 16 KiB")
	}
	if err := json.Unmarshal(b, &c, json.RejectUnknownMembers(true)); err != nil {
		// Avoid echoing potentially sensitive or terminal-controlled input.
		return Config{}, errors.New("invalid JSON, duplicate or unknown field, or incorrect field type")
	}
	return c, c.Validate()
}

// Validate applies the same policy floor to new and persisted configurations.
func (c Config) Validate() error {
	if c.Version != 1 {
		return errors.New("version must be 1")
	}
	if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 3600 {
		return errors.New("timeout_seconds must be an integer from 1 to 3600")
	}
	core := defaults().Required
	if !slices.Equal(c.Required, core) && !slices.Equal(c.Required, append(core, "race")) {
		return errors.New("required must contain formatting, build, vet, unit in order, optionally followed by race")
	}
	return nil
}

// Pin the directory while opening its child. Never follow either policy link.
// Nonblocking open lets us reject a FIFO without waiting for a writer.
func open(root string, create bool) (*os.File, error) {
	path := filepath.Join(root, dir)
	if create {
		if err := os.Mkdir(path, 0755); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	parent, err := os.OpenFile(path, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	flags := os.O_RDONLY | unix.O_NONBLOCK
	if create {
		flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
	}
	fd, err := unix.Openat(int(parent.Fd()), file, flags|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0644)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), Path), nil
}

// Init exclusively creates a policy. A partial write leaves an invalid file
// for inspection, never an automatic overwrite on retry.
func Init(root string) error {
	b, err := json.Marshal(defaults())
	if err != nil {
		return err
	}
	f, err := open(root, true)
	if err != nil {
		return fmt.Errorf("create %s: %w", Path, err)
	}
	_, err = f.Write(append(b, '\n'))
	return errors.Join(err, f.Close())
}

func Load(root string) (Config, error) {
	f, err := open(root, false)
	if err != nil {
		return Config{}, fmt.Errorf("open %s (run sdlc init in a new project): %w", Path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Config{}, err
	}
	if !info.Mode().IsRegular() {
		return Config{}, errors.New(Path + " must be a regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return Config{}, err
	}
	c, err := parse(data)
	if err != nil {
		return Config{}, fmt.Errorf("%s: %w", Path, err)
	}
	mod, err := os.Lstat(filepath.Join(root, "go.mod"))
	if err != nil {
		return Config{}, fmt.Errorf("expected go.mod at project root: %w", err)
	}
	if !mod.Mode().IsRegular() {
		return Config{}, errors.New("go.mod must be a regular file")
	}
	return c, nil
}
