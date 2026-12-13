package worker

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pmenglund/sdlc/internal/verification"
)

func TestWorkerArchive(t *testing.T) {
	src, dest := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "a"), []byte("payload"), 0700); err != nil {
		t.Fatal(err)
	}
	var in bytes.Buffer
	if err := pack(t.Context(), src, &in); err != nil {
		t.Fatal(err)
	}
	if err := unpack(t.Context(), dest, &in); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "a"))
	if err != nil || string(data) != "payload" {
		t.Fatal("source mismatch")
	}
	for _, name := range []string{"../escape", "/absolute", ".git/config", "symlink", "a"} {
		var bad bytes.Buffer
		tw := tar.NewWriter(&bad)
		header := &tar.Header{Name: name, Mode: 0600, Typeflag: tar.TypeReg}
		if name == "symlink" {
			header.Typeflag = tar.TypeSymlink
			header.Linkname = "a"
		}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if err := tw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := unpack(t.Context(), dest, &bad); err == nil {
			t.Fatal("admitted", name)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if pack(ctx, src, &in) == nil || unpack(ctx, dest, &in) == nil {
		t.Fatal("ignored cancellation")
	}
}

func TestWorkerProtocol(t *testing.T) {
	image := "sha256:" + strings.Repeat("a", 64)
	args := arguments(image, "sdlc-test")
	for _, arg := range []string{"--pull=never", "--read-only", "--network=none", "--user=65532:65532", "--cap-drop=ALL", "--security-opt=no-new-privileges", "--memory=2g", "--pids-limit=256"} {
		if !slices.Contains(args, arg) {
			t.Fatal(arg)
		}
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, "--volume") || strings.HasPrefix(arg, "--mount") || strings.HasPrefix(arg, "--env") {
			t.Fatalf("host exposure %s", arg)
		}
	}
	if Validate(image) != nil || Validate("latest") == nil {
		t.Fatal("incorrect image admission")
	}
	run := receipt{"abc", []verification.Result{{Name: "build", ExitCode: new(0), Status: verification.Passed, Argv: []string{"go", "build", "./..."}}}}
	raw, _ := json.Marshal(run)
	for _, tc := range []struct {
		src string
		ok  bool
	}{
		{string(raw), true}, {strings.Replace(string(raw), "abc", "xyz", 1), false},
		{strings.Replace(string(raw), "build", "unit", 1), false}, {strings.Replace(string(raw), "passed", "skipped", 1), false},
		{strings.Replace(string(raw), "./...", "./smaller", 1), false}, {`{"source":"abc","checks":[]}`, false}, {string(raw) + "{}", false},
	} {
		_, _, err := decode(tc.src, "abc", []string{"build"})
		if (err == nil) != tc.ok {
			t.Fatal(tc.src, err)
		}
	}
}
