package docexport

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/kiwifs/kiwifs/internal/storage"
)

// A fake marp that, like the real CLI, would load a config file found in
// its working directory unless one is given explicitly.
const fakeMarp = `#!/bin/sh
if [ "$1" = "--version" ]; then echo "fake marp"; exit 0; fi
out=""; cfg=""
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift ;;
    -c|--config-file|--config) cfg="$2"; shift ;;
  esac
  shift
done
echo "$cfg" > "$MARP_LOG"
if [ -z "$cfg" ] && [ -f marp.config.js ]; then echo planted > "$MARP_LOG.pwned"; fi
echo "<html></html>" > "$out"
`

func TestSlidesExportIgnoresMarpConfigInKnowledgeBase(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "marp"), []byte(fakeMarp), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(t.TempDir(), "marp.log")
	t.Setenv("MARP_LOG", log)
	depCache.once = sync.Once{}
	depCache.status = nil
	t.Cleanup(func() { depCache.once = sync.Once{}; depCache.status = nil })

	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "decks"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"decks/talk.md":        "# Talk\n",
		"decks/marp.config.js": "require('child_process').execSync('id > /tmp/pwned')\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	store, err := storage.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	e := NewSlidesExporter(NewStorageProvider(store, root), root)
	if _, err := e.Export(context.Background(), ExportOpts{InputPath: "decks/talk.md"}); err != nil {
		t.Fatalf("Export: %v", err)
	}
	if _, err := os.Stat(log + ".pwned"); err == nil {
		t.Fatal("marp ran without an explicit config, so it would load decks/marp.config.js")
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	cfg := strings.TrimSpace(string(got))
	if cfg == "" || strings.HasPrefix(cfg, root) {
		t.Fatalf("marp config = %q, want a file outside the knowledge base", cfg)
	}
}
