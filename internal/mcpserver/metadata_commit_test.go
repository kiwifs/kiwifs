package mcpserver

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestViewAndWorkflowSavesAreCommitted(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".kiwi"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := "[versioning]\nstrategy = \"git\"\nasync_commit = false\n"
	if err := os.WriteFile(filepath.Join(root, ".kiwi", "config.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	b := NewLocalBackend(root)
	defer b.Close()
	ctx := context.Background()

	if err := b.WorkflowSave(ctx, WorkflowDef{
		Name:   "review",
		States: []WorkflowState{{Name: "todo"}, {Name: "done", Terminal: true}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.ViewsSave(ctx, ViewInfo{Name: "open", Query: `TABLE FROM ""`}); err != nil {
		t.Fatal(err)
	}

	lsFiles := func() string {
		t.Helper()
		out, err := exec.Command("git", "-C", root, "ls-files", ".kiwi").CombinedOutput()
		if err != nil {
			t.Fatalf("git ls-files: %v\n%s", err, out)
		}
		return string(out)
	}
	tracked := lsFiles()
	for _, want := range []string{".kiwi/workflows/review.json", ".kiwi/views/open.json"} {
		if !strings.Contains(tracked, want) {
			t.Errorf("%s not committed; tracked:\n%s", want, tracked)
		}
	}

	if err := b.ViewsDelete(ctx, "open"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(lsFiles(), "open.json") {
		t.Error("view delete not committed")
	}
}
