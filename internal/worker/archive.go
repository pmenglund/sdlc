// Package worker transfers bounded, regular-file snapshots into an offline
// container. Only the coordinator has access to the container runtime.
package worker

import (
	"archive/tar"
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const byteLimit = 64 << 20
const entryLimit = 20000

func safe(name string) bool {
	return filepath.IsLocal(name) && name != "." && filepath.Clean(name) == name && !strings.Contains("/"+name+"/", "/.git/")
}

func pack(ctx context.Context, dir string, out io.Writer) error {
	tw := tar.NewWriter(out)
	left, count := int64(byteLimit), 0
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name, err := filepath.Rel(dir, path)
		if err != nil || !safe(name) {
			return errors.New("invalid snapshot path")
		}
		i, err := d.Info()
		count++
		if err != nil || !i.Mode().IsRegular() || i.Size() > left || count > entryLimit {
			return errors.New("invalid or oversized worker input")
		}
		left -= i.Size()
		mode := int64(0600)
		if i.Mode()&0111 != 0 {
			mode = 0700
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: i.Size(), Typeflag: tar.TypeReg}); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, err = io.CopyN(tw, f, i.Size())
		return errors.Join(err, f.Close())
	})
	return errors.Join(err, tw.Close())
}

func unpack(ctx context.Context, dir string, in io.Reader) error {
	tr := tar.NewReader(io.LimitReader(in, 2*byteLimit))
	left := int64(byteLimit)
	for count := 0; ; count++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil || count >= entryLimit || !safe(h.Name) || h.Typeflag != tar.TypeReg || h.Size < 0 || h.Size > left || (h.Mode != 0600 && h.Mode != 0700) {
			return errors.New("invalid worker archive")
		}
		left -= h.Size
		path := filepath.Join(dir, h.Name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fs.FileMode(h.Mode))
		if err != nil {
			return err
		}
		_, err = io.CopyN(f, tr, h.Size)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
}
