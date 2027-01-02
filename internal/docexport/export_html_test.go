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

const argsMarp = `#!/bin/sh
if [ "$1" = "--version" ]; then echo "fake marp"; exit 0; fi
echo "$*" > "$MARP_LOG"
out=""
while [ $# -gt 0 ]; do
  case "$1" in -o) out="$2"; shift ;; esac
  shift
done
echo x > "$out"
`

func TestSlidesBrowserFormatsNeverEnableHTML(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell stub")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "marp"), []byte(argsMarp), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	log := filepath.Join(t.TempDir(), "marp.log")
	t.Setenv("MARP_LOG", log)
	depCache.once = sync.Once{}
	depCache.status = nil
	t.Cleanup(func() { depCache.once = sync.Once{}; depCache.status = nil })

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "deck.md"), []byte("# Deck\n\n<iframe src=\"file:///etc/hosts\"></iframe>\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := storage.NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	e := NewSlidesExporter(NewStorageProvider(store, root), root)

	for _, format := range []string{"pdf", "PDF", " Pdf ", "pptx", "PPTX"} {
		res, err := e.Export(context.Background(), ExportOpts{InputPath: "deck.md", SlideFormat: format})
		if err != nil {
			t.Fatalf("%q: %v", format, err)
		}
		args, _ := os.ReadFile(log)
		fields := strings.Fields(string(args))
		has := func(flag string) bool {
			for _, f := range fields {
				if f == flag {
					return true
				}
			}
			return false
		}
		if has("--html") || !has("--no-html") {
			t.Errorf("%q: marp args %q must disable HTML", format, args)
		}
		if res.ContentType == "text/html; charset=utf-8" {
			t.Errorf("%q: exported as HTML", format)
		}
	}

	if _, err := e.Export(context.Background(), ExportOpts{InputPath: "deck.md", SlideFormat: "png"}); err == nil {
		t.Error("unknown slide_format should be rejected")
	}
}

func TestPDFTeXEnginesGetNoMath(t *testing.T) {
	for _, engine := range []string{"xelatex", "pdflatex", "lualatex", "tectonic"} {
		from := pdfInputFormat(engine)
		for _, ext := range []string{"-raw_tex", "-raw_attribute", "-tex_math_dollars", "-tex_math_single_backslash", "-tex_math_double_backslash", "-latex_macros"} {
			if !strings.Contains(from, ext) {
				t.Errorf("%s: reader %q lacks %s", engine, from, ext)
			}
		}
	}
	if strings.Contains(pdfInputFormat("typst"), "tex_math") {
		t.Error("typst should keep math")
	}
}
