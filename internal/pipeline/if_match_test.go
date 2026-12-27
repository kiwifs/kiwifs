package pipeline

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestIfMatchNeverRecreatesADeletedFile(t *testing.T) {
	p, _, dir := newTestPipeline(t)
	ctx := context.Background()

	res, err := p.Write(ctx, "page.md", []byte("# v1\n"), "t")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Delete(ctx, "page.md", "t"); err != nil {
		t.Fatal(err)
	}

	for _, tag := range []string{res.ETag, "*"} {
		if _, err := p.WriteWithOpts(ctx, "page.md", []byte("# stale\n"), "t", WriteOpts{IfMatch: tag}); !errors.Is(err, ErrConflict) {
			t.Errorf("If-Match %q on a deleted file: err = %v, want ErrConflict", tag, err)
		}
		files := []struct {
			Path    string
			Content []byte
		}{{Path: "page.md", Content: []byte("# stale\n")}}
		if _, err := p.BulkWriteIfMatch(ctx, files, map[string]string{"page.md": tag}, "t", ""); !errors.Is(err, ErrConflict) {
			t.Errorf("bulk If-Match %q on a deleted file: err = %v, want ErrConflict", tag, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "page.md")); !os.IsNotExist(err) {
		t.Fatalf("deleted page was recreated: %v", err)
	}

	if _, err := p.WriteWithOpts(ctx, "page.md", []byte("# fresh\n"), "t", WriteOpts{}); err != nil {
		t.Fatalf("a write without If-Match must still create the file: %v", err)
	}
	if _, err := p.WriteWithOpts(ctx, "page.md", []byte("# again\n"), "t", WriteOpts{IfMatch: "*"}); err != nil {
		t.Fatalf("If-Match * must match an existing file: %v", err)
	}
}
