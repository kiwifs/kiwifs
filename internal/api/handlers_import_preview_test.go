package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func postImportJSON(t *testing.T, s *Server, route string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/kiwi/import/"+route, strings.NewReader(string(raw)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	return rec
}

func TestImportPreviewMarkdownUsesPath(t *testing.T) {
	s, root := buildSQLiteTestServer(t)
	dir := filepath.Join(root, "incoming")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte("---\nstatus: open\n---\n\n# Note\n\nHello.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, route := range []string{"preview", "infer-fields"} {
		rec := postImportJSON(t, s, route, map[string]any{"from": "markdown", "path": dir, "prefix": "docs"})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", route, rec.Code, rec.Body.String())
		}
	}

	rec := postImportJSON(t, s, "preview", map[string]any{"from": "markdown", "path": dir, "prefix": "docs"})
	var resp previewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(resp.Records) != 1 {
		t.Fatalf("records = %d, want 1: %s", len(resp.Records), rec.Body.String())
	}
}

func TestImportPreviewObsidianVault(t *testing.T) {
	s, root := buildSQLiteTestServer(t)
	vault := filepath.Join(root, "vault")
	if err := os.MkdirAll(filepath.Join(vault, ".obsidian"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vault, "one.md"), []byte("---\nstatus: open\n---\n# One\nSee [[two]].\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, route := range []string{"preview", "infer-fields"} {
		rec := postImportJSON(t, s, route, map[string]any{"from": "obsidian", "path": vault, "prefix": "vault"})
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", route, rec.Code, rec.Body.String())
		}
	}

	rec := postImportJSON(t, s, "preview", map[string]any{"from": "obsidian", "path": vault, "prefix": "vault"})
	var resp previewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(resp.Records) != 1 {
		t.Fatalf("records = %d, want 1: %s", len(resp.Records), rec.Body.String())
	}
	if body := resp.Records[0].BodyPreview; !strings.HasPrefix(body, "# One") {
		t.Fatalf("body preview = %q, want it to start with the heading", body)
	}

	rec = postImportJSON(t, s, "preview", map[string]any{"from": "obsidian"})
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "path is required for obsidian") {
		t.Fatalf("missing path: status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestImportPreviewSQLiteUsesQuery(t *testing.T) {
	s, root := buildSQLiteTestServer(t)
	db, err := sql.Open("sqlite", filepath.Join(root, "data.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE issues (key TEXT, title TEXT); INSERT INTO issues VALUES ('A-1', 'one'), ('A-2', 'two')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	rec := postImportJSON(t, s, "preview", map[string]any{
		"from":  "sqlite",
		"db":    "data.db",
		"query": "SELECT key, title FROM issues WHERE key = 'A-2'",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp previewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v (%s)", err, rec.Body.String())
	}
	if len(resp.Records) != 1 {
		t.Fatalf("records = %d, want 1: %s", len(resp.Records), rec.Body.String())
	}
}

func TestImportRefusesFilesOutsideRoot(t *testing.T) {
	s, root := buildSQLiteTestServer(t)
	outside := filepath.Join(t.TempDir(), "secret.csv")
	if err := os.WriteFile(outside, []byte("key,value\nAWS_SECRET,hunter2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.csv")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, ".kiwi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".kiwi", "keys.csv"), []byte("key\nsecret\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	bodies := []map[string]any{
		{"from": "csv", "file": outside},
		{"from": "csv", "file": "../" + filepath.Base(filepath.Dir(outside)) + "/secret.csv"},
		{"from": "csv", "file": "link.csv"},
		{"from": "csv", "file": ".kiwi/keys.csv"},
		{"from": "json", "file": "/etc/passwd"},
		{"from": "sqlite", "db": outside, "query": "SELECT 1"},
		{"from": "markdown", "path": filepath.Dir(outside)},
	}
	for _, body := range bodies {
		body["prefix"] = "leak"
		for _, route := range []string{"preview", "infer-fields"} {
			rec := postImportJSON(t, s, route, body)
			if rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "hunter2") {
				t.Errorf("%s %v: status %d: %s", route, body, rec.Code, rec.Body.String())
			}
		}
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/kiwi/import", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("import %v: status %d: %s", body, rec.Code, rec.Body.String())
		}
	}
	if _, err := os.Stat(filepath.Join(root, "leak")); err == nil {
		t.Fatal("an import from outside the root wrote pages")
	}

	req := httptest.NewRequest(http.MethodPost, "/api/kiwi/ingest", strings.NewReader(`{"file":"`+filepath.Join(filepath.Dir(outside), "report.pdf")+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "inside the knowledge base") {
		t.Fatalf("ingest outside root: status %d: %s", rec.Code, rec.Body.String())
	}
}
