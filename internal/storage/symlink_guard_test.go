package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSymlinksCannotReachInternalOrOutsidePaths(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "kb")
	for _, d := range []string{".kiwi", ".git", "notes"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite := func(p, s string) {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(filepath.Join(root, ".kiwi", "config.toml"), "api_key = 'secret'")
	mustWrite(filepath.Join(root, ".git", "config"), "[core]")
	mustWrite(filepath.Join(parent, "outside.md"), "outside")
	mustWrite(filepath.Join(root, "notes", "ok.md"), "ok")
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	link("../.kiwi/config.toml", "notes/leak.md")
	link(".kiwi", "kiwidir")
	link(".git", "gitdir")
	link("../outside.md", "out.md")
	link("../missing/new.md", "dangling.md")
	link("ok.md", "notes/alias.md")

	s, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	for _, p := range []string{"notes/leak.md", "kiwidir/config.toml", "gitdir/config", "out.md", "dangling.md"} {
		if _, err := s.Read(ctx, p); !errors.Is(err, ErrPathDenied) {
			t.Errorf("Read(%s) = %v, want ErrPathDenied", p, err)
		}
		if _, err := ResolveInRoot(root, p); !errors.Is(err, ErrPathDenied) {
			t.Errorf("ResolveInRoot(%s) = %v, want ErrPathDenied", p, err)
		}
	}
	for _, p := range []string{"kiwidir/new.toml", "gitdir/hooks/post-commit", "dangling.md"} {
		if err := s.Write(ctx, p, []byte("x")); !errors.Is(err, ErrPathDenied) {
			t.Errorf("Write(%s) = %v, want ErrPathDenied", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(parent, "missing")); err == nil {
		t.Error("a write followed a dangling symlink out of root")
	}
	if _, err := s.List(ctx, "kiwidir"); !errors.Is(err, ErrPathDenied) {
		t.Errorf("List(kiwidir) = %v, want ErrPathDenied", err)
	}

	if got, err := s.Read(ctx, "notes/alias.md"); err != nil || string(got) != "ok" {
		t.Errorf("Read of an in-root symlink = %q, %v", got, err)
	}
	if err := s.Delete(ctx, "notes/leak.md"); err != nil {
		t.Errorf("deleting a bad symlink must work: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".kiwi", "config.toml")); err != nil {
		t.Errorf("deleting the symlink removed its target: %v", err)
	}
	if _, err := s.Read(ctx, ".kiwi/rules.md"); errors.Is(err, ErrPathDenied) {
		t.Errorf(".kiwi/rules.md must stay readable: %v", err)
	}
}
