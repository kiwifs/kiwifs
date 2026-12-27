package importer

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func drain(t *testing.T, src Source) []Record {
	t.Helper()
	recs, errs := src.Stream(context.Background())
	var out []Record
	for r := range recs {
		out = append(out, r)
	}
	if err := <-errs; err != nil {
		t.Fatal(err)
	}
	return out
}

// A symlinked file or a hidden folder in the source must not be copied into
// the knowledge base.
func TestFolderImportsSkipSymlinksAndHiddenEntries(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(secret, []byte("hunter2"), 0o644); err != nil {
		t.Fatal(err)
	}
	setup := func(t *testing.T, attachDir string) string {
		dir := t.TempDir()
		for _, d := range []string{attachDir, ".hidden", filepath.Join(attachDir, ".cache")} {
			os.MkdirAll(filepath.Join(dir, d), 0o755)
		}
		os.WriteFile(filepath.Join(dir, "note.md"), []byte("# Note\n"), 0o644)
		os.WriteFile(filepath.Join(dir, attachDir, "ok.png"), []byte("png"), 0o644)
		os.WriteFile(filepath.Join(dir, ".hidden", "x.png"), []byte("hunter2"), 0o644)
		os.WriteFile(filepath.Join(dir, attachDir, ".cache", "y.png"), []byte("hunter2"), 0o644)
		os.WriteFile(filepath.Join(dir, attachDir, ".env.png"), []byte("hunter2"), 0o644)
		if err := os.Symlink(secret, filepath.Join(dir, attachDir, "leak.png")); err != nil {
			t.Fatal(err)
		}
		os.Symlink(secret, filepath.Join(dir, "linked.md"))
		return dir
	}
	check := func(t *testing.T, recs []Record) {
		t.Helper()
		sawImage := false
		for _, r := range recs {
			if data, _ := r.Fields["_binary_data"].([]byte); strings.Contains(string(data), "hunter2") {
				t.Errorf("record %s copied a symlinked or hidden file", r.PrimaryKey)
			}
			if raw, _ := r.Fields["_raw_content"].(string); strings.Contains(raw, "hunter2") {
				t.Errorf("record %s copied a symlinked or hidden file", r.PrimaryKey)
			}
			if strings.HasSuffix(r.PrimaryKey, "ok.png") {
				sawImage = true
			}
		}
		if !sawImage {
			t.Error("the regular attachment was not imported")
		}
	}

	t.Run("markdown", func(t *testing.T) {
		src, err := NewMarkdown(setup(t, "img"), MarkdownOpts{})
		if err != nil {
			t.Fatal(err)
		}
		defer src.Close()
		check(t, drain(t, src))
	})
	t.Run("obsidian", func(t *testing.T) {
		src, err := NewObsidian(setup(t, "attachments"))
		if err != nil {
			t.Fatal(err)
		}
		defer src.Close()
		check(t, drain(t, src))
	})
}
