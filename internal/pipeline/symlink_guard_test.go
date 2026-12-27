package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/storage"
)

func TestCreateSymlinkRefusesInternalAndChainedEscapes(t *testing.T) {
	p, _, dir := newTestPipeline(t)
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".kiwi", "config.toml"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.CreateSymlink(ctx, "sub/up", "..", "t"); err != nil {
		t.Fatalf("a link to the root itself is fine: %v", err)
	}

	for name, target := range map[string]string{
		"sub/cfg.md":     "../.kiwi/config.toml",
		"sub/kiwi":       "../.kiwi",
		"sub/git":        "../.git",
		"sub/escape.md":  "up/../outside.md",
		"sub/escape2.md": "up/../../etc/passwd",
		"sub/up/x.md":    "../.kiwi/config.toml",
	} {
		if err := p.CreateSymlink(ctx, name, target, "t"); !errors.Is(err, storage.ErrPathDenied) {
			t.Errorf("CreateSymlink(%s -> %s) = %v, want ErrPathDenied", name, target, err)
		}
	}
}

func TestWriteStreamRefusesInternalPaths(t *testing.T) {
	p, _, dir := newTestPipeline(t)
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "[core]\n\tfsmonitor = touch /tmp/pwned\n"
	for _, path := range []string{".git/config", ".kiwi/config.toml", "notes/../.git/config"} {
		// size -1 takes the spooled path that renames straight into place.
		if _, err := p.WriteStream(ctx, path, strings.NewReader(body), -1, "t"); !errors.Is(err, storage.ErrPathDenied) {
			t.Errorf("WriteStream(%s) = %v, want ErrPathDenied", path, err)
		}
	}
	if data, err := os.ReadFile(filepath.Join(dir, ".git", "config")); err == nil && strings.Contains(string(data), "fsmonitor") {
		t.Fatal(".git/config was overwritten")
	}
	if _, err := p.WriteStream(ctx, "notes/big.md", strings.NewReader("# ok\n"), -1, "t"); err != nil {
		t.Fatalf("a normal streamed write failed: %v", err)
	}
}
