package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func aggregate(t *testing.T, s *Server, where string) (int, string) {
	t.Helper()
	q := url.Values{"group_by": {"status"}, "calc": {"count"}, "where": {where}}
	req := httptest.NewRequest(http.MethodGet, "/api/kiwi/query/aggregate?"+q.Encode(), nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func TestAggregateWhereBackslashQuoteIsNotSQL(t *testing.T) {
	s, _ := buildSQLiteTestServer(t)
	mustPutFile(t, s, "a.md", "---\nstatus: active\n---\n# A\n")
	mustPutFile(t, s, "b.md", "---\nstatus: draft\n---\n# B\n")

	for _, where := range []string{
		`status = 'x\' UNION SELECT name, 1 FROM sqlite_master --'`,
		`status = "x\" UNION SELECT name, 1 FROM sqlite_master --"`,
	} {
		code, body := aggregate(t, s, where)
		if strings.Contains(body, "file_meta") || strings.Contains(body, "sqlite_") {
			t.Fatalf("where %q leaked schema: %d %s", where, code, body)
		}
	}

	code, body := aggregate(t, s, `status = "active"`)
	if code != http.StatusOK {
		t.Fatalf("plain where: %d %s", code, body)
	}
	var resp aggregateResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Groups) != 1 || resp.Groups["active"] == nil {
		t.Fatalf("where status = active should leave one group, got %s", body)
	}
}
