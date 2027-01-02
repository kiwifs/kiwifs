package mcpserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/spaces"
)

func TestQualifiedReadTools(t *testing.T) {
	m := spaces.NewManager(nil)
	t.Cleanup(func() { m.Close() })
	for _, name := range []string{"Home", "Lab", "Private"} {
		root := t.TempDir()
		cfg := &config.Config{Versioning: config.VersioningConfig{Strategy: "none"}, Search: config.SearchConfig{Engine: "sqlite"}}
		cfg.Server.PublicURL = "https://wiki.test"
		if name == "Private" {
			cfg.Auth = config.AuthConfig{Type: "perspace", APIKeys: []config.APIKeyEntry{{Key: "private"}}}
		}
		for file, content := range map[string]string{"Specs.md": "# " + name + " hardware\n\n[[space:Home/Index]]", "Index.md": "[[space:Lab/Specs#Disk]]"} {
			if err := os.WriteFile(filepath.Join(root, file), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.AddSpace(name, root, cfg); err != nil {
			t.Fatal(err)
		}
	}
	home, _ := m.GetSpace("Home")
	h := m.Handler()
	remote := NewRemoteBackend("http://kiwi.test", "", "Home")
	remote.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Result(), nil
	})
	for name, b := range map[string]Backend{"embedded": NewStackBackend(home.Stack), "remote": remote} {
		t.Run(name, func(t *testing.T) {
			args := map[string]any{"path": "space:Lab/Specs#Disk", "resolve_links": true}
			read := mustCallTool(t, handleRead(b), "kiwi_read", args)
			if !strings.Contains(read, "Lab hardware") || !strings.Contains(read, "https://wiki.test/page/Home/Index.md") {
				t.Fatal(read)
			}
			peek := mustCallTool(t, handlePeek(b), "kiwi_peek", args)
			backlinks := mustCallTool(t, handleBacklinks(b), "kiwi_backlinks", args)
			for _, got := range []string{peek, backlinks} {
				if !strings.Contains(got, "space:Home/Index.md") || strings.Contains(got, "Private") {
					t.Fatal(got)
				}
			}
			for _, tool := range []string{"kiwi_read", "kiwi_peek", "kiwi_backlinks"} {
				handler := handleRead(b)
				if tool == "kiwi_peek" {
					handler = handlePeek(b)
				}
				if tool == "kiwi_backlinks" {
					handler = handleBacklinks(b)
				}
				failure := func(space string) string {
					return mustCallToolError(t, handler, tool, map[string]any{"path": "space:" + space + "/Specs"})
				}
				if denied, missing := failure("Private"), failure("Unknown"); denied != missing {
					t.Errorf("%s denied %q missing %q", tool, denied, missing)
				}
			}
			// Dispatching a qualified read must not redirect the next local operation.
			if got := mustCallTool(t, handleRead(b), "kiwi_read", map[string]any{"path": "Specs.md"}); !strings.Contains(got, "Home hardware") {
				t.Fatal(got)
			}
		})
	}
}

func TestRemoteQualifiedReadRequiresRouting(t *testing.T) {
	r := NewRemoteBackend("http://kiwi.test", "", "")
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		w.WriteString("wrong default space")
		return w.Result(), nil
	})
	mustCallToolError(t, handleRead(r), "kiwi_read", map[string]any{"path": "space:Missing/Specs"})
}
