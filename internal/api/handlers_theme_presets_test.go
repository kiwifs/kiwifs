package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
)

func TestGetThemePresets_EmptyWhenDirMissing(t *testing.T) {
	s := buildTestServer(t)

	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/theme/presets", nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Presets        []map[string]any `json:"presets"`
		AllowedPresets *[]string        `json:"allowedPresets"`
		Errors         []map[string]any `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(resp.Presets) != 0 {
		t.Errorf("expected 0 presets, got %d", len(resp.Presets))
	}
	if resp.AllowedPresets != nil {
		t.Errorf("expected nil allowedPresets, got %v", *resp.AllowedPresets)
	}
	if len(resp.Errors) != 0 {
		t.Errorf("expected 0 errors, got %v", resp.Errors)
	}
}

func TestGetThemePresets_LoadsValidAndReportsInvalid(t *testing.T) {
	s, dir := buildTestServerWithRoot(t)

	themesDir := filepath.Join(dir, ".kiwi", "themes")
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		t.Fatal(err)
	}

	validJSON := `{
		"name": "Corporate Light",
		"description": "Brand palette",
		"light": { "primary": "hsl(210 90% 45%)", "background": "hsl(0 0% 100%)" },
		"dark": { "primary": "hsl(210 90% 60%)", "background": "hsl(220 20% 10%)" }
	}`
	if err := os.WriteFile(filepath.Join(themesDir, "corporate-light.json"), []byte(validJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "broken.json"), []byte(`{not valid json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(themesDir, "empty.json"), []byte(`{"name": "Empty"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// Non-JSON files should be ignored.
	if err := os.WriteFile(filepath.Join(themesDir, "README.md"), []byte("# Themes"), 0o644); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/theme/presets", nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Presets []struct {
			ID          string            `json:"id"`
			Name        string            `json:"name"`
			Description string            `json:"description"`
			Light       map[string]string `json:"light"`
			Dark        map[string]string `json:"dark"`
			Source      string            `json:"source"`
		} `json:"presets"`
		Errors []struct {
			File  string `json:"file"`
			Error string `json:"error"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(resp.Presets) != 1 {
		t.Fatalf("expected 1 valid preset, got %d: %+v", len(resp.Presets), resp.Presets)
	}
	got := resp.Presets[0]
	if got.ID != "corporate-light" || got.Name != "Corporate Light" || got.Source != "workspace" {
		t.Errorf("unexpected preset metadata: %+v", got)
	}
	if got.Light["primary"] != "hsl(210 90% 45%)" {
		t.Errorf("unexpected light primary: %q", got.Light["primary"])
	}

	if len(resp.Errors) != 2 {
		t.Fatalf("expected 2 validation errors (broken.json + empty.json), got %d: %+v", len(resp.Errors), resp.Errors)
	}
	files := map[string]string{}
	for _, e := range resp.Errors {
		files[e.File] = e.Error
	}
	if _, ok := files["broken.json"]; !ok {
		t.Errorf("expected broken.json in errors, got %+v", resp.Errors)
	}
	if _, ok := files["empty.json"]; !ok {
		t.Errorf("expected empty.json in errors, got %+v", resp.Errors)
	}
}

func TestGetThemePresets_CustomDirAndAllowedPresets(t *testing.T) {
	dir, pipe, cstore := buildTestPipeline(t)
	customDir := filepath.Join(dir, "brand", "themes")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatal(err)
	}

	p1 := `{"name": "Corporate Light", "light": {"primary": "hsl(200 80% 50%)"}}`
	p2 := `{"name": "Secret Theme", "light": {"primary": "hsl(300 80% 50%)"}}`
	if err := os.WriteFile(filepath.Join(customDir, "corporate-light.json"), []byte(p1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customDir, "secret.json"), []byte(p2), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{}
	cfg.Storage.Root = dir
	cfg.UI.Theme.PresetsDir = "brand/themes/"
	cfg.UI.Theme.AllowedPresets = []string{"default", "corporate-light"}
	s := NewServer(cfg, pipe, nil, cstore, nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/theme/presets", nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Presets []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"presets"`
		AllowedPresets *[]string `json:"allowedPresets"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if resp.AllowedPresets == nil || len(*resp.AllowedPresets) != 2 {
		t.Fatalf("expected 2 allowedPresets, got %v", resp.AllowedPresets)
	}
	if len(resp.Presets) != 1 || resp.Presets[0].ID != "corporate-light" {
		t.Fatalf("expected only corporate-light preset, got %+v", resp.Presets)
	}
}

func TestGetThemePresets_RejectsPathTraversal(t *testing.T) {
	dir, pipe, cstore := buildTestPipeline(t)
	outsideDir := filepath.Join(filepath.Dir(dir), "outside-themes")
	if err := os.MkdirAll(outsideDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outsideDir) })
	if err := os.WriteFile(filepath.Join(outsideDir, "leaked.json"), []byte(`{"name": "Leaked", "light": {"primary": "red"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{}
	cfg.Storage.Root = dir
	cfg.UI.Theme.PresetsDir = "../outside-themes"
	s := NewServer(cfg, pipe, nil, cstore, nil, nil, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/theme/presets", nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "Leaked") {
		t.Fatalf("response leaked outside workspace preset: %s", rec.Body.String())
	}
}

func TestGetThemePresets_ErrorsOmitServerPaths(t *testing.T) {
	s, dir := buildTestServerWithRoot(t)
	themesDir := filepath.Join(dir, ".kiwi", "themes")
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	big := `{"light":{"primary":"` + strings.Repeat("a", 70<<10) + `"}}`
	if err := os.WriteFile(filepath.Join(themesDir, "big.json"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(themesDir, "locked.json")
	if err := os.WriteFile(locked, []byte(`{"light":{"primary":"red"}}`), 0o000); err != nil {
		t.Fatal(err)
	}
	unreadable := os.Geteuid() != 0

	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/kiwi/theme/presets", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), dir) {
		t.Fatalf("response exposes the server path: %s", rec.Body.String())
	}
	var resp struct {
		Errors []themePresetError `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	errs := map[string]string{}
	for _, e := range resp.Errors {
		errs[e.File] = e.Error
	}
	if !strings.Contains(errs["big.json"], "64 KB") {
		t.Errorf("big.json error = %q, want size error", errs["big.json"])
	}
	if unreadable && errs["locked.json"] != "cannot read file" {
		t.Errorf("locked.json error = %q, want %q", errs["locked.json"], "cannot read file")
	}
}
