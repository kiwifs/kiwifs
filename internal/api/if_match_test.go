package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPutWithIfMatchOnDeletedFileConflicts(t *testing.T) {
	s := buildTestServer(t)
	mustPutFile(t, s, "page.md", "# v1\n")
	etag := doRequest(t, s, http.MethodGet, "/api/kiwi/file?path=page.md", "").Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag on GET")
	}
	if rec := doRequest(t, s, http.MethodDelete, "/api/kiwi/file?path=page.md", ""); rec.Code != http.StatusOK && rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest(http.MethodPut, "/api/kiwi/file?path=page.md", strings.NewReader("# stale\n"))
	req.Header.Set("If-Match", etag)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("stale PUT after delete: %d %s, want 409", rec.Code, rec.Body.String())
	}
	if rec := doRequest(t, s, http.MethodGet, "/api/kiwi/file?path=page.md", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted page came back: GET %d", rec.Code)
	}
}
