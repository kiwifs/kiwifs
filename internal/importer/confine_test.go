package importer

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveWithinRoot(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	for _, p := range []string{"data/a.csv", ".kiwi/config.toml", ".git/config"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "secret"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret"), filepath.Join(root, "data", "link.csv")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "dirlink")); err != nil {
		t.Fatal(err)
	}

	for _, ok := range []string{"data/a.csv", filepath.Join(root, "data", "a.csv"), "data", "."} {
		if _, err := ResolveWithinRoot(root, ok); err != nil {
			t.Errorf("ResolveWithinRoot(%q) = %v, want ok", ok, err)
		}
	}
	for _, bad := range []string{
		filepath.Join(outside, "secret"),
		"../" + filepath.Base(outside) + "/secret",
		"data/link.csv",
		"dirlink/secret",
		".kiwi/config.toml",
		".git/config",
		"/etc/passwd",
	} {
		if _, err := ResolveWithinRoot(root, bad); !errors.Is(err, ErrPathOutsideRoot) {
			t.Errorf("ResolveWithinRoot(%q) = %v, want ErrPathOutsideRoot", bad, err)
		}
	}
}
