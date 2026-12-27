package api

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestViews_ListReturnsEmptyArrayAfterDelete(t *testing.T) {
	s := buildTestServer(t)

	// Save a view so .kiwi/views exists on disk, then delete it.
	req := httptest.NewRequest(http.MethodPut, "/api/kiwi/views/temp-view", strings.NewReader(`{"query":"TABLE title","layout":"table"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT view: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/kiwi/views/temp-view", nil)
	rec = httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE view: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/kiwi/views", nil)
	rec = httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET views: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"views":null`) {
		t.Fatalf("expected empty JSON array for views, got %s", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"views":[]`) {
		t.Fatalf("expected views:[], got %s", rec.Body.String())
	}
}

func TestViews_ExecuteEvaluatesComposedFormulas(t *testing.T) {
	s, _ := buildSQLiteTestServer(t)

	mustPutFile(t, s, "items/widget.md", "---\ntitle: hello\nprice: 10\ntax: 5\nstatus: done\n---\n# Widget\n")

	viewJSON := `{
		"query": "TABLE title, price, tax, status FROM \"items/\"",
		"layout": "table",
		"columns": [
			{"property": "doubled_total", "formula": "(price + tax) * 2"},
			{"property": "title_plus_one", "formula": "length(title) + 1"},
			{"property": "rounded_scaled", "formula": "round((price + tax) / 4, 1) * 2"},
			{"property": "badge", "formula": "if(status, \"it's ok, ready\", \"pending\")"},
			{"property": "bad_formula", "formula": "price / 0"}
		]
	}`
	req := httptest.NewRequest(http.MethodPut, "/api/kiwi/views/pricing", strings.NewReader(viewJSON))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT view: %d %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/kiwi/views/pricing/execute", nil)
	rec = httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET execute view: %d %s", rec.Code, rec.Body.String())
	}

	var resp struct {
		Rows []map[string]any `json:"rows"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("unmarshal response: %v (%s)", err, rec.Body.String())
	}
	if len(resp.Rows) != 1 {
		t.Fatalf("expected 1 row, got %d (%s)", len(resp.Rows), rec.Body.String())
	}

	row := resp.Rows[0]
	assertFloat := func(field string, want float64) {
		t.Helper()
		got, ok := row[field].(float64)
		if !ok {
			t.Fatalf("row[%q] = %T (%v), want float64(%v)", field, row[field], row[field], want)
		}
		if math.Abs(got-want) > 1e-9 {
			t.Errorf("row[%q] = %v, want %v", field, got, want)
		}
	}

	assertFloat("doubled_total", 30.0)
	assertFloat("title_plus_one", 6.0)
	assertFloat("rounded_scaled", 7.6)
	if row["badge"] != "it's ok, ready" {
		t.Errorf("row[badge] = %v, want %q", row["badge"], "it's ok, ready")
	}
	if _, exists := row["bad_formula"]; exists {
		t.Errorf("expected failing formula column bad_formula to be omitted, got %v", row["bad_formula"])
	}
}
