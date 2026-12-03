package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newStore(t *testing.T) (*Local, string) {
	t.Helper()
	root := t.TempDir()
	s, err := NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	return s, root
}

func TestWriteThenReadInsideAllowedDirs(t *testing.T) {
	s, root := newStore(t)
	for _, p := range []string{"content/accueil.json", "content/schema/a.schema.json", "uploads/img.jpg"} {
		if err := s.Write(p, []byte("x")); err != nil {
			t.Fatalf("Write(%q): %v", p, err)
		}
		got, err := s.Read(p)
		if err != nil || string(got) != "x" {
			t.Fatalf("Read(%q) = %q, %v", p, got, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "content", "accueil.json")); err != nil {
		t.Fatalf("file not on disk: %v", err)
	}
}

func TestRejectsForbiddenPaths(t *testing.T) {
	s, _ := newStore(t)
	cases := map[string]string{
		"parent traversal":     "content/../secret.json",
		"leading traversal":    "../content/a.json",
		"deep traversal":       "content/a/../../../etc/passwd",
		"absolute":             "/etc/passwd",
		"outside whitelist":    "src/App.tsx",
		"root file":            "index.html",
		"prefix lookalike":     "contentx/a.json",
		"whitelist dir itself": "content",
		"empty":                "",
		"nul byte":             "content/a\x00.json",
		"backslash traversal":  `content\..\..\x`,
	}
	for name, p := range cases {
		t.Run(name, func(t *testing.T) {
			if err := s.Write(p, []byte("x")); !errors.Is(err, ErrPathNotAllowed) {
				t.Errorf("Write(%q) = %v, want ErrPathNotAllowed", p, err)
			}
			if _, err := s.Read(p); !errors.Is(err, ErrPathNotAllowed) {
				t.Errorf("Read(%q) = %v, want ErrPathNotAllowed", p, err)
			}
		})
	}
}

func TestRejectsSymlinkEscape(t *testing.T) {
	s, root := newStore(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	// content/link -> dossier hors du site
	if err := os.MkdirAll(filepath.Join(root, "content"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "content", "link")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write("content/link/new.json", []byte("x")); !errors.Is(err, ErrPathNotAllowed) {
		t.Errorf("write through dir symlink = %v", err)
	}
	if _, err := s.Read("content/link/secret"); !errors.Is(err, ErrPathNotAllowed) {
		t.Errorf("read through dir symlink = %v", err)
	}
	// content/file -> fichier hors du site
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "content", "f.json")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write("content/f.json", []byte("x")); !errors.Is(err, ErrPathNotAllowed) {
		t.Errorf("write over file symlink = %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(outside, "secret")); string(got) != "s" {
		t.Errorf("outside file modified: %q", got)
	}
}

func TestRejectsWholeDirSymlinkedOut(t *testing.T) {
	s, root := newStore(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "uploads")); err != nil {
		t.Fatal(err)
	}
	if err := s.Write("uploads/a.jpg", []byte("x")); !errors.Is(err, ErrPathNotAllowed) {
		t.Errorf("write = %v", err)
	}
}

func TestReadMissingFile(t *testing.T) {
	s, _ := newStore(t)
	if _, err := s.Read("content/nope.json"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("err = %v, want ErrNotExist", err)
	}
}

func TestNewLocalRequiresExistingDir(t *testing.T) {
	if _, err := NewLocal(filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Error("expected error for missing root")
	}
}
