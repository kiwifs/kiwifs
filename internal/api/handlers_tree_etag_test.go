package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func getTree(t *testing.T, s *Server, inm string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/tree", nil)
	if inm != "" {
		req.Header.Set("If-None-Match", inm)
	}
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	return rec
}

func TestTree_ConditionalGet(t *testing.T) {
	s := buildTestServer(t)
	mustPutFile(t, s, "a.md", "# A\n")

	first := getTree(t, s, "")
	if first.Code != http.StatusOK {
		t.Fatalf("tree: %d", first.Code)
	}
	etag := first.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag on tree")
	}
	if cc := first.Header().Get("Cache-Control"); !strings.Contains(cc, "no-cache") {
		t.Errorf("Cache-Control = %q", cc)
	}

	if rec := getTree(t, s, etag); rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
		t.Fatalf("unchanged tree: %d %q", rec.Code, rec.Body.String())
	}
	if rec := getTree(t, s, `"other", W/`+etag); rec.Code != http.StatusNotModified {
		t.Fatalf("tag list with weak match: %d", rec.Code)
	}

	mustPutFile(t, s, "b.md", "# B\n")
	rec := getTree(t, s, etag)
	if rec.Code != http.StatusOK {
		t.Fatalf("changed tree: %d", rec.Code)
	}
	if rec.Header().Get("ETag") == etag {
		t.Fatal("ETag did not change with the tree")
	}
}

func TestPutLeadingSlashPath(t *testing.T) {
	s := buildTestServer(t)
	mustPutFile(t, s, "/probes/x.md", "# x\n")
	mustPutFile(t, s, "probes/x.md", "# x\n")

	body := getTree(t, s, "").Body.String()
	if n := strings.Count(body, `"path":"probes/x.md"`); n != 1 {
		t.Fatalf("probes/x.md appears %d times in tree: %s", n, body)
	}
	if strings.Contains(body, `"/probes/x.md"`) {
		t.Fatalf("tree has a leading-slash spelling: %s", body)
	}
}

func TestTree_CacheInvalidation(t *testing.T) {
	s, dir := buildTestServerWithRoot(t)
	mustPutFile(t, s, "a.md", "# A\n")
	if body := getTree(t, s, "").Body.String(); !strings.Contains(body, `"a.md"`) {
		t.Fatalf("tree missing a.md: %s", body)
	}

	mustPutFile(t, s, "b.md", "# B\n")
	if body := getTree(t, s, "").Body.String(); !strings.Contains(body, `"b.md"`) {
		t.Fatalf("pipeline write not reflected in cached tree: %s", body)
	}

	// Edits the pipeline never sees are picked up once the TTL lapses.
	if err := os.WriteFile(filepath.Join(dir, "c.md"), []byte("# C\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if body := getTree(t, s, "").Body.String(); strings.Contains(body, `"c.md"`) {
		t.Fatalf("expected cached tree before TTL: %s", body)
	}
	old := treeCacheTTL
	treeCacheTTL = time.Nanosecond
	t.Cleanup(func() { treeCacheTTL = old })
	if body := getTree(t, s, "").Body.String(); !strings.Contains(body, `"c.md"`) {
		t.Fatalf("out-of-band file missing after TTL: %s", body)
	}
}
