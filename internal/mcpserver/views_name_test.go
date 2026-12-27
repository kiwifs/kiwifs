package mcpserver

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestViewToolsRejectNamesOutsideViewsDir(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "kb")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(parent, "outside.json")
	if err := os.WriteFile(outside, []byte(`{"name":"x","query":"secret"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	b := NewLocalBackend(root)
	defer b.Close()
	ctx := context.Background()

	for _, name := range []string{"../../../outside", "../../outside", "a/b", `a\b`, ".."} {
		if v, err := b.ViewsGet(ctx, name); err == nil {
			t.Errorf("ViewsGet(%q) = %+v, want error", name, v)
		}
		if err := b.ViewsSave(ctx, ViewInfo{Name: name, Query: "q"}); err == nil {
			t.Errorf("ViewsSave(%q) succeeded, want error", name)
		}
		if err := b.ViewsDelete(ctx, name); err == nil {
			t.Errorf("ViewsDelete(%q) succeeded, want error", name)
		}
	}

	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("file outside the knowledge base was removed: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(parent, "*.json")); len(matches) != 1 {
		t.Fatalf("files written outside the knowledge base: %v", matches)
	}
}
