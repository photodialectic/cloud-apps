package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoot_FindsMarker(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, Marker), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub", "deep")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got, err := Root(sub)
	if err != nil {
		t.Fatalf("Root: %v", err)
	}
	if got != dir {
		t.Fatalf("Root = %q, want %q", got, dir)
	}
}

func TestRoot_NotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := Root(dir)
	if err == nil {
		t.Fatal("expected ErrNotFound, got nil")
	}
}

func TestComposePath(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, Marker), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ComposePath(filepath.Join(dir, "sub"))
	if err != nil {
		t.Fatalf("ComposePath: %v", err)
	}
	want := filepath.Join(dir, Marker)
	if got != want {
		t.Fatalf("ComposePath = %q, want %q", got, want)
	}
}
