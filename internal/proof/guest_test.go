package proof

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Run real guest code with the absolute path of a readable synthetic secret.
func TestGuestIsolation(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "synthetic")
	if err := os.WriteFile(secret, []byte("test-credential"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNTHETIC_CREDENTIAL", "test-credential")
	root := t.TempDir()
	files := map[string]string{"go.mod": "module example.org/isolation\n\ngo 1.27.0\n", "main.go": fmt.Sprintf(`package main
import ("fmt";"os")
func main() {
 if len(os.Args)>1 {for {}}
 if _, err:=os.ReadFile(%q);err==nil || os.Getenv("SYNTHETIC_CREDENTIAL")!="" {panic("exposed")}
 if err:=os.WriteFile(%q,[]byte("modified"),0600);err==nil {panic("writable")}
 fmt.Println("denied")
}`, secret, secret)}
	for p, v := range files {
		if err := os.WriteFile(filepath.Join(root, p), []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	g, err := buildGuest(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer g.close()
	got, err := g.run(t.Context(), nil)
	if err != nil || got != "denied\n" {
		t.Fatalf("%q: %v", got, err)
	}
	if b, err := os.ReadFile(secret); err != nil || string(b) != "test-credential" {
		t.Fatal("host file changed")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := g.run(ctx, []string{"hang"}); err == nil || ctx.Err() == nil {
		t.Fatal("unbounded guest")
	}
}

func TestIsolatedRootTests(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.org/restricted\n\ngo 1.27.0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(t.TempDir(), "private")
	if err := os.WriteFile(secret, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYNTHETIC_CREDENTIAL", "synthetic")
	source := fmt.Sprintf(`package restricted
import ("testing";"os")
func TestCredential(t *testing.T){
 if _,err:=os.ReadFile(%q);err==nil||os.Getenv("SYNTHETIC_CREDENTIAL")!=""{t.Fatal("host readable")}
}`, secret)
	if err := os.WriteFile(filepath.Join(root, "read_test.go"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := IsolatedTests(t.Context(), root); err != nil {
		t.Fatal(err)
	}
}
