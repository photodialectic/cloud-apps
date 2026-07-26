package envfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestParse_PreservesCommentsAndOrder(t *testing.T) {
	in := `# top comment
BASE_DOMAIN=example.com

# auth section
TRAEFIK_DASHBOARD_USER=admin
TRAEFIK_DASHBOARD_PASSWORD_HASH=$$apr1$$xyz$$ph
`
	f, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	if got := f.String(); got != in {
		t.Errorf("round-trip mismatch:\ngot:\n%s\nwant:\n%s", got, in)
	}
}

func TestSet_ExistingInPlace(t *testing.T) {
	in := `A=1
B=2
C=3
`
	f, err := Parse([]byte(in))
	if err != nil {
		t.Fatal(err)
	}
	f.Set("B", "updated")
	want := `A=1
B=updated
C=3
`
	if got := f.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSet_NewAppends(t *testing.T) {
	f, _ := Parse([]byte("A=1\n"))
	f.Set("B", "2")
	want := `A=1
B=2
`
	if got := f.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestSet_PreservesLeadingComment(t *testing.T) {
	in := `# comment for B
B=old
`
	f, _ := Parse([]byte(in))
	f.Set("B", "new")
	// Set rewrites the value in place but does not touch the comment on the
	// previous line (that only happens on Remove).
	want := `# comment for B
B=new
`
	if got := f.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRemove_KeepsComments(t *testing.T) {
	// Remove only deletes the key line; comments are left in place (the
	// comment-dropping heuristic was removed as too fragile).
	in := `A=1
# FREECAD creds
FREECAD_USER=admin
FREECAD_PASSWORD_HASH=hash
B=2
`
	f, _ := Parse([]byte(in))
	if !f.Remove("FREECAD_USER") {
		t.Fatal("Remove returned false")
	}
	want := `A=1
# FREECAD creds
FREECAD_PASSWORD_HASH=hash
B=2
`
	if got := f.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRemove_UnrelatedCommentPreserved(t *testing.T) {
	in := `# general config
A=1
B=2
`
	f, _ := Parse([]byte(in))
	f.Remove("A")
	want := `# general config
B=2
`
	if got := f.String(); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestRemove_Absent(t *testing.T) {
	f, _ := Parse([]byte("A=1\n"))
	if f.Remove("Z") {
		t.Fatal("Remove returned true for absent key")
	}
}

func TestGet(t *testing.T) {
	f, _ := Parse([]byte("A=hello\nB=\"quoted\"\n"))
	if got := f.Get("A"); got != "hello" {
		t.Errorf("A = %q, want %q", got, "hello")
	}
	if got := f.Get("B"); got != "\"quoted\"" {
		t.Errorf("B = %q, want %q", got, "\"quoted\"")
	}
	if got := f.Get("Z"); got != "" {
		t.Errorf("Z = %q, want empty", got)
	}
}

func TestHas(t *testing.T) {
	f, _ := Parse([]byte("A=1\n"))
	if !f.Has("A") {
		t.Error("Has(A) = false, want true")
	}
	if f.Has("Z") {
		t.Error("Has(Z) = true, want false")
	}
}

func TestRead_MissingFileIsEmpty(t *testing.T) {
	f, err := Read(filepath.Join(t.TempDir(), "nope.env"))
	if err != nil {
		t.Fatalf("Read missing file: %v", err)
	}
	f.Set("X", "1")
	if got := f.String(); got != "X=1\n" {
		t.Errorf("got %q, want %q", got, "X=1\n")
	}
}

func TestEscape(t *testing.T) {
	if got := Escape("$apr1$xyz$ph"); got != "$$apr1$$xyz$$ph" {
		t.Errorf("got %q", got)
	}
	if got := Escape("no-dollar"); got != "no-dollar" {
		t.Errorf("got %q", got)
	}
}

func TestEnsureBlock(t *testing.T) {
	in := `BASE_DOMAIN=example.com
TRAEFIK_DASHBOARD_USER=admin
`
	f, _ := Parse([]byte(in))
	f.EnsureBlock("FREECAD auth", []string{"FREECAD_USER", "FREECAD_PASSWORD_HASH"})
	got := f.String()
	if !strings.Contains(got, "FREECAD_USER") || !strings.Contains(got, "FREECAD_PASSWORD_HASH") {
		t.Errorf("missing keys:\n%s", got)
	}
	if !strings.Contains(got, "# FREECAD auth") {
		t.Errorf("missing header:\n%s", got)
	}
	// Existing keys not duplicated.
	if strings.Count(got, "TRAEFIK_DASHBOARD_USER") != 1 {
		t.Errorf("duplicate TRAEFIK_DASHBOARD_USER:\n%s", got)
	}
}

func TestRoundTripWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	in := "# comment\nA=1\n\nB=2\n"
	mustWrite(t, path, in)
	f, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Write(path); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != in {
		t.Errorf("write round-trip mismatch:\ngot:\n%s\nwant:\n%s", out, in)
	}
}
