package artifact

import (
	"os"
	"path/filepath"
	"testing"
)

func TestProtectedFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "suite")
	type data struct {
		Value string `json:"value"`
	}
	pin, err := Write(file, data{"original"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Write(file, data{"other"}); err == nil {
		t.Fatal("overwritten")
	}
	var record data
	if got, err := Load(file, &record); err != nil || got != pin || record.Value != "original" {
		t.Fatal(record, err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(link); err == nil {
		t.Fatal("accepted a symlink")
	}
	for _, raw := range []string{`{"value":"A","value":"B"}`, `{"VALUE":"A"}`, `{"value":"original","allow":true}`} {
		if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(file, &record); err == nil {
			t.Fatalf("accepted %s", raw)
		}
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(file); err == nil {
		t.Fatal("public artifact directory")
	}
}
