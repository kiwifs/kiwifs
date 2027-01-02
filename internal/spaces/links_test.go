package spaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/links"
)

func linkFixture(t *testing.T) (*Manager, http.Handler) {
	t.Helper()
	m := NewManager(nil)
	t.Cleanup(func() { m.Close() })
	cfg := minimalCfg()
	cfg.Server.PublicURL = "https://wiki.test"
	cfg.Search.Engine = "sqlite"
	cfg.Auth = config.AuthConfig{Type: "perspace", APIKeys: []config.APIKeyEntry{
		{Key: "all", Scope: "write"},
		{Key: "home", Space: "Home", Scope: "read"},
		{Key: "lab", Space: "Lab", Scope: "write"},
		{Key: "team", Prefix: "team/", Scope: "read"},
	}}
	for _, name := range []string{"Home", "Lab", "Other"} {
		root := t.TempDir()
		pages := map[string]string{"team/Index.md": "[[space:Home/team/Specs#Disk]]", "private/Notes.md": "[[space:Home/team/Specs.md]]"}
		if name == "Home" {
			pages = map[string]string{"team/Specs.md": "# Hardware\n", "team/Index.md": "[[Specs]] [[space:Home/team/Specs.md]]", "private/Source.md": "[[Specs]]"}
		}
		if name == "Lab" {
			pages["team/Index.md"] = "[[space:Home/team/Specs#Disk|read]] [[space:Home/Specs]] [[space:Home/private/Source]] [[space:Home/../Specs]]"
			pages["Specs.md"] = "# Wrong"
		}
		for path, body := range pages {
			full := filepath.Join(root, path)
			if err := os.MkdirAll(filepath.Dir(full), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte(body), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.AddSpace(name, root, FilterKeysForSpace(cfg, name)); err != nil {
			t.Fatal(err)
		}
	}
	return m, m.Handler()
}

func linkRequest(t *testing.T, h http.Handler, key, route, body string) string {
	t.Helper()
	method := "GET"
	if body != "" {
		method = "POST"
	}
	r := httptest.NewRequest(method, "/api/kiwi/"+route, strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer "+key)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("%s %s: %d %s", key, route, w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestSpaceLinksExactAndScoped(t *testing.T) {
	m, h := linkFixture(t)
	const route = "Lab/file?path=team/Index.md&resolve_links=true"
	const raw = "[[space:Home/team/Specs#Disk|read]]"
	const resolved = "[read](https://wiki.test/page/Home/team/Specs.md#Disk)"
	for _, key := range []string{"all", "lab", "team", "all"} {
		got := linkRequest(t, h, key, route, "")
		if strings.Contains(got, resolved) != (key != "lab") || strings.Contains(got, raw) != (key == "lab") ||
			!strings.Contains(got, "[[space:Home/Specs]]") || !strings.Contains(got, "[[space:Home/../Specs]]") ||
			strings.Contains(got, "/page/Home/private/") != (key == "all") {
			t.Errorf("%s: %s", key, got)
		}
	}
	const body = `{"content":"[[space:Home/team/Specs#Disk|read]] [[space:Home/private/Source]] [[Specs]] ![[space:Home/team/Specs]]"}`
	got := linkRequest(t, h, "team", "Lab/resolve-links", body)
	if !strings.Contains(got, resolved) || !strings.Contains(got, "[[space:Home/private/Source]] [[Specs]] ![[space:Home/team/Specs]]") {
		t.Fatal(got)
	}
	// The registry is live. Reusing the same source after removal must
	// produce exactly the response a denied reader received.
	denied := linkRequest(t, h, "lab", route, "")
	if err := m.RemoveSpace("Home"); err != nil {
		t.Fatal(err)
	}
	if missing := linkRequest(t, h, "all", route, ""); missing != denied {
		t.Fatalf("missing %q, denied %q", missing, denied)
	}
}

func TestSpaceBacklinksFilterBothEnds(t *testing.T) {
	_, h := linkFixture(t)
	const route = "Home/backlinks?path=/team/Specs.md"
	for _, tc := range []struct {
		key  string
		want []links.Entry
	}{
		{"team", []links.Entry{{Path: "team/Index.md", Count: 2}, {Space: "Lab", Path: "team/Index.md", Count: 1}, {Space: "Other", Path: "team/Index.md", Count: 1}}},
		{"home", []links.Entry{{Path: "private/Source.md", Count: 1}, {Path: "team/Index.md", Count: 2}}},
	} {
		var result struct{ Backlinks []links.Entry }
		got := linkRequest(t, h, tc.key, route, "")
		if err := json.Unmarshal([]byte(got), &result); err != nil || !reflect.DeepEqual(result.Backlinks, tc.want) {
			t.Errorf("%s: %s (%v)", tc.key, got, err)
		}
	}
	if got := linkRequest(t, h, "team", "Home/backlinks?path=private/Source.md", ""); !strings.Contains(got, `"backlinks":[]`) {
		t.Fatal(got)
	}
	if got := linkRequest(t, h, "team", "Home/peek?path=team/Specs.md", ""); strings.Contains(got, "private/") || !strings.Contains(got, "space:Lab/team/Index.md") {
		t.Fatal(got)
	}
}

func TestSpaceLinkGraphAndLintRespectReader(t *testing.T) {
	m, h := linkFixture(t)
	for _, key := range []string{"all", "lab", "all"} {
		graph := linkRequest(t, h, key, "Lab/graph", "")
		if strings.Contains(graph, `"target_space":"Home"`) != (key == "all") || strings.Contains(graph, "space:Home/Specs") || strings.Contains(graph, "../Specs") {
			t.Fatalf("%s graph: %s", key, graph)
		}
	}
	const page = `{"content":"[[space:Home/team/Specs#Disk]]"}`
	if got := linkRequest(t, h, "all", "Lab/lint", page); strings.Contains(got, "broken-link") {
		t.Fatal(got)
	}
	denied := linkRequest(t, h, "lab", "Lab/lint", page)
	if !strings.Contains(denied, "broken-link") {
		t.Fatal(denied)
	}
	if err := m.RemoveSpace("Home"); err != nil {
		t.Fatal(err)
	}
	if got := linkRequest(t, h, "all", "Lab/lint", page); got != denied {
		t.Fatal(got)
	}
	if got := linkRequest(t, h, "all", "Lab/links/broken", ""); !strings.Contains(got, "space:Home/team/Specs#Disk") || strings.Contains(got, `"match"`) {
		t.Fatal(got)
	}
}
