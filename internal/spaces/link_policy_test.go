package spaces

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/schema"
)

func TestSpaceLinkPolicyChanges(t *testing.T) {
	m, h := linkFixture(t)
	home, _ := m.GetSpace("Home")
	const route = "/api/kiwi/Lab/file?path=team/Index.md&resolve_links=true"
	get := func(etag string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", route, nil)
		r.Header.Set("Authorization", "Bearer all")
		r.Header.Set("If-None-Match", etag)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatalf("unsafe cache response %d %v", w.Code, w.Header())
		}
		return w
	}
	first := get("")
	if first.Header().Get("ETag") == "" || !strings.Contains(first.Body.String(), "/page/Home/") {
		t.Fatal(first.Body.String())
	}
	home.Server.ReloadAuth(&config.AuthConfig{Type: "perspace", APIKeys: []config.APIKeyEntry{{Key: "rotated"}}})
	if got := get(first.Header().Get("ETag")); strings.Contains(got.Body.String(), "/page/Home/") {
		t.Fatal(got.Body.String())
	}
}

func TestSpaceLinkScopedSymlink(t *testing.T) {
	m, h := linkFixture(t)
	home, _ := m.GetSpace("Home")
	if err := os.Symlink(filepath.Join(home.Root, "private", "Source.md"), filepath.Join(home.Root, "team", "alias.md")); err != nil {
		t.Skip(err)
	}
	const body = `{"content":"[[space:Home/team/alias]]"}`
	if got := linkRequest(t, h, "team", "Lab/resolve-links", body); !strings.Contains(got, "[[space:Home/team/alias]]") {
		t.Fatal(got)
	}
	if got := linkRequest(t, h, "all", "Lab/resolve-links", body); !strings.Contains(got, "/page/Home/team/alias.md") {
		t.Fatal(got)
	}
}

func TestUnlistedPeekDoesNotDiscoverSources(t *testing.T) {
	m := NewManager(nil)
	t.Cleanup(func() { m.Close() })
	cfg := minimalCfg()
	cfg.Space.Visibility = "unlisted"
	cfg.Search.Engine = "sqlite"
	cfg.Auth = config.AuthConfig{Type: "perspace", APIKeys: []config.APIKeyEntry{{Key: "member"}}}
	root := t.TempDir()
	for file, data := range map[string]string{"A.md": "# Visible", "Secret.md": "[[A]]"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := m.AddSpace("Home", root, cfg); err != nil {
		t.Fatal(err)
	}
	h := m.Handler()
	for _, key := range []string{"guest", "member"} {
		got := linkRequest(t, h, key, "Home/peek?path=A.md", "")
		if !strings.Contains(got, "Visible") || strings.Contains(got, "Secret.md") != (key == "member") {
			t.Fatal(got)
		}
	}
}

func TestOfflineLinksAndRename(t *testing.T) {
	root, lab, other := t.TempDir(), t.TempDir(), t.TempDir()
	cfg := minimalCfg()
	cfg.Space.Name = "Home"
	cfg.Spaces = []config.SpaceConfig{{Name: "Lab", Root: lab}}
	if err := os.Mkdir(filepath.Join(root, ".kiwi"), 0755); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal([]persistedEntry{{Name: "Other", Root: other}})
	for path, body := range map[string]string{
		filepath.Join(root, ".kiwi", "spaces.json"): string(data),
		filepath.Join(root, "Index.md"):             "[[space:Lab/Specs#Disk]]",
		filepath.Join(lab, "Specs.md"):              "# Hardware",
		filepath.Join(lab, "Guide.md"):              "[[Specs]]",
		filepath.Join(other, "Guide.md"):            "[[space:Lab/Specs.md]]",
	} {
		if err := os.WriteFile(path, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	v := OfflineLinks(root, cfg)
	ctx := t.Context()
	labView, ok := v.Target(ctx, links.WikiTarget{Space: "Lab", Page: "Specs"})
	if !ok {
		t.Fatal("missing Lab/Specs")
	}
	if got := strings.Join(labView.Incoming(ctx, "Specs.md"), ","); got != "Guide.md,space:Home/Index.md,space:Other/Guide.md" {
		t.Fatal(got)
	}
	broken := func() bool {
		result, err := schema.LintWithSpaces(ctx, root, v)
		if err != nil {
			t.Fatal(err)
		}
		for _, issue := range result.Issues {
			if issue.Kind == "broken-link" && issue.Target == "space:Lab/Specs#Disk" {
				return true
			}
		}
		return false
	}
	if broken() {
		t.Fatal("existing link flagged")
	}
	if err := os.Rename(filepath.Join(lab, "Specs.md"), filepath.Join(lab, "Moved.md")); err != nil {
		t.Fatal(err)
	}
	if !broken() {
		t.Fatal("missing rename warning")
	}
	if _, err := os.Stat(filepath.Join(lab, ".kiwi")); !os.IsNotExist(err) {
		t.Fatal("lint touched destination state")
	}
}

func TestSpaceLinkNameDelimiters(t *testing.T) {
	m := NewManager(nil)
	t.Cleanup(func() { m.Close() })
	for _, name := range []string{"Home/Team", "Home#Team"} {
		if err := m.RegisterServer(name, t.TempDir(), nil); err == nil {
			t.Errorf("accepted %q", name)
		}
		if err := m.AddSpace(name, t.TempDir(), minimalCfg()); err == nil {
			t.Errorf("accepted %q", name)
		}
		if _, err := m.CreateSpace(name, t.TempDir(), ""); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
}
