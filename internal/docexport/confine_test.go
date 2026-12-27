package docexport

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/storage"
)

func TestBibliographyAndCSLStayInsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.bib")
	if err := os.WriteFile(outside, []byte("@misc{k}"), 0o644); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(root, ".kiwi", "references"), 0o755)
	os.WriteFile(filepath.Join(root, ".kiwi", "config.toml"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(root, ".kiwi", "references", "refs.bib"), []byte("@misc{k}"), 0o644)
	os.Symlink(outside, filepath.Join(root, "linked.bib"))

	for _, bib := range []string{outside, "../" + filepath.Base(filepath.Dir(outside)) + "/secret.bib", "linked.bib", ".kiwi/config.toml"} {
		if _, err := appendBibliographyArgs(nil, ExportOpts{Bibliography: bib}, root); err == nil {
			t.Errorf("bibliography %q was accepted", bib)
		}
	}
	args, err := appendBibliographyArgs(nil, ExportOpts{Bibliography: ".kiwi/references/refs.bib"}, root)
	if err != nil || len(args) == 0 {
		t.Fatalf("references bibliography refused: %v", err)
	}

	cslOutside := strings.TrimSuffix(outside, ".bib") + ".csl"
	os.WriteFile(cslOutside, []byte("<style/>"), 0o644)
	rel, _ := filepath.Rel(filepath.Join(root, ".kiwi", "references"), strings.TrimSuffix(cslOutside, ".csl"))
	if got := resolveCSLStyle(rel, root); got != "" {
		t.Errorf("csl_style %q resolved outside root to %s", rel, got)
	}
}

func TestPDFEngineAllowlist(t *testing.T) {
	if !IsAvailable("pandoc") {
		t.Skip("pandoc not installed")
	}
	root := t.TempDir()
	store, _ := storage.NewLocal(root)
	os.WriteFile(filepath.Join(root, "a.md"), []byte("# A\n"), 0o644)
	e := NewPDFExporter(NewStorageProvider(store, root), root)
	for _, engine := range []string{"weasyprint", "/bin/sh", "wkhtmltopdf"} {
		_, err := e.Export(context.Background(), ExportOpts{Format: FormatPDF, InputPath: "a.md", PDFEngine: engine})
		if err == nil || !strings.Contains(err.Error(), "unsupported pdf_engine") {
			t.Errorf("engine %q: %v", engine, err)
		}
	}
}

func TestCleanInputPath(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "notes"), 0o755)
	os.Symlink(t.TempDir(), filepath.Join(root, "out"))
	for _, p := range []string{".kiwi", ".git/config", "out", "out/x.md"} {
		if got, err := CleanInputPath(root, p); err == nil {
			t.Errorf("CleanInputPath(%q) = %q, want error", p, got)
		}
	}
	for in, want := range map[string]string{"notes": "notes", "../notes": "notes", "/notes/a.md": "notes/a.md", ".": "."} {
		got, err := CleanInputPath(root, in)
		if err != nil || got != want {
			t.Errorf("CleanInputPath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

func TestSelfContainedHTMLEmbedsOnlyKnowledgeBaseImages(t *testing.T) {
	if !IsAvailable("pandoc") {
		t.Skip("pandoc not installed")
	}
	root := t.TempDir()
	secret := filepath.Join(t.TempDir(), "secret.txt")
	os.WriteFile(secret, []byte("hunter2-secret"), 0o644)
	os.MkdirAll(filepath.Join(root, "notes"), 0o755)
	os.MkdirAll(filepath.Join(root, ".kiwi"), 0o755)
	os.WriteFile(filepath.Join(root, ".kiwi", "config.toml"), []byte("hunter2-config"), 0o644)
	os.WriteFile(filepath.Join(root, "notes", "pic.png"), []byte("\x89PNG\r\n\x1a\nKBIMAGE"), 0o644)
	page := "# Page\n\n![pic](pic.png)\n\n" +
		`<img src="` + secret + `">` + "\n\n" +
		`<iframe src="file://` + secret + `"></iframe>` + "\n\n" +
		`<img src="../.kiwi/config.toml">` + "\n\n" +
		`<script src="` + secret + `"></script>` + "\n"
	os.WriteFile(filepath.Join(root, "notes", "page.md"), []byte(page), 0o644)

	store, _ := storage.NewLocal(root)
	e := NewHTMLExporter(NewStorageProvider(store, root), root)
	res, err := e.Export(context.Background(), ExportOpts{Format: FormatHTML, InputPath: "notes/page.md", SelfContained: true, Theme: "paper"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(res.Data)
	for _, leak := range []string{"hunter2", "aHVudGVyM", "dW50ZXIy", "1bnRlcj"} {
		if strings.Contains(out, leak) {
			t.Fatalf("self-contained export embedded a file outside the knowledge base (%s)", leak)
		}
	}
	if !strings.Contains(out, "data:image/png;base64,") {
		t.Error("the page's own image was not inlined")
	}
}
