package dataview

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
)

func setupFunctionContextDB(t *testing.T) *sql.DB {
	t.Helper()
	db := setupRollupDB(t)

	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS page_records (
		path TEXT NOT NULL,
		block_index INTEGER NOT NULL,
		kind TEXT NOT NULL,
		record_index INTEGER NOT NULL,
		json TEXT NOT NULL DEFAULT '{}',
		PRIMARY KEY (path, block_index, record_index)
	)`); err != nil {
		t.Fatal(err)
	}

	// Update existing rollup pages with tags/labels so outer vs target frontmatter differs.
	updates := []struct {
		path string
		fm   map[string]any
	}{
		{"datasets/sales.md", map[string]any{
			"title":         "Sales",
			"kind":          "dataset",
			"tags":          []string{"outer-only"},
			"fallback_tags": []string{"a", "b"},
		}},
		{"datasets/revenue.md", map[string]any{
			"title":         "Revenue",
			"kind":          "dataset",
			"fallback_tags": []string{"b", "c", "d"},
		}},
		{"notes/cleaning.md", map[string]any{
			"title": "Cleaning",
			"tags":  []string{"sql", "etl"},
		}},
		{"notes/blending.md", map[string]any{
			"title": "Blending",
			"tags":  []string{"ml"},
		}},
	}
	for _, u := range updates {
		fm, _ := json.Marshal(u.fm)
		if _, err := db.Exec(`UPDATE file_meta SET frontmatter = ? WHERE path = ?`, string(fm), u.path); err != nil {
			t.Fatal(err)
		}
	}

	// Add flatten fixture pages (including a mixed object + non-object entries array and nested array).
	extraPages := []struct {
		path string
		fm   map[string]any
	}{
		{"events/mixed.md", map[string]any{
			"title": "Mixed",
			"entries": []any{
				map[string]any{"actor": "alice", "tags": []string{"go", "db"}},
				map[string]any{"actor": "bob", "tags": []string{"ui"}},
				"not-an-object",
			},
			"matrix": []any{
				[]string{"a", "b"},
				[]string{"c"},
			},
			"tags": []string{"alpha", "beta"},
		}},
	}
	for _, p := range extraPages {
		fm, _ := json.Marshal(p.fm)
		if _, err := db.Exec(`INSERT INTO file_meta(path, frontmatter, tasks, updated_at) VALUES (?, ?, '[]', ?)`,
			p.path, string(fm), "2026-04-24T12:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}

	// Add record fixtures covering: record override, fallback to page, explicit null, and orphan page without file_meta.
	records := []struct {
		path    string
		block   int
		kind    string
		index   int
		payload map[string]any
	}{
		{"datasets/sales.md", 0, "item", 0, map[string]any{"name": "override", "tags": []string{"rec-tag", "shared"}}},
		{"datasets/sales.md", 0, "item", 1, map[string]any{"name": "inherit"}},
		{"datasets/sales.md", 0, "item", 2, map[string]any{"name": "explicit-null", "tags": nil}},
		{"datasets/orphan.md", 0, "item", 0, map[string]any{"name": "orphan", "tags": []string{"solo"}}},
	}
	for _, r := range records {
		raw, _ := json.Marshal(r.payload)
		if _, err := db.Exec(
			`INSERT INTO page_records(path, block_index, kind, record_index, json) VALUES (?, ?, ?, ?, ?)`,
			r.path, r.block, r.kind, r.index, string(raw)); err != nil {
			t.Fatal(err)
		}
	}

	// Link from orphan record page (which has no file_meta row) to notes/cleaning.
	if _, err := db.Exec(
		`INSERT INTO links(source, target, target_lc, relation) VALUES (?, ?, ?, ?)`,
		"datasets/orphan.md", "notes/cleaning", "notes/cleaning", "related-notes"); err != nil {
		t.Fatal(err)
	}

	return db
}

func TestIntegration_ContainsAndLengthInRecords(t *testing.T) {
	db := setupFunctionContextDB(t)
	defer db.Close()
	exec := NewExecutor(db)

	t.Run("bare contains respects record override, page fallback, and explicit null", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE name FROM RECORDS "item" WHERE contains(tags, "rec-tag")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 || res.Rows[0]["name"] != "override" {
			t.Fatalf("got %+v, want single row override", res.Rows)
		}

		// Bare contains should fall back to parent page for "inherit", but NOT for "explicit-null" or "override".
		res, err = exec.Query(context.Background(),
			`TABLE name FROM RECORDS "item" WHERE contains(tags, "outer-only")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 || res.Rows[0]["name"] != "inherit" {
			t.Fatalf("got %+v, want single row inherit", res.Rows)
		}

		// Orphan record (no file_meta row) should still match its own tags.
		res, err = exec.Query(context.Background(),
			`TABLE name FROM RECORDS "item" WHERE contains(tags, "solo")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 || res.Rows[0]["name"] != "orphan" {
			t.Fatalf("got %+v, want single row orphan", res.Rows)
		}
	})

	t.Run("record and page prefixes scope contains and length strictly", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE name FROM RECORDS "item" WHERE contains(record.tags, "outer-only")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 0 {
			t.Fatalf("record.tags must not inherit page tags, got %+v", res.Rows)
		}

		res, err = exec.Query(context.Background(),
			`TABLE name FROM RECORDS "item" WHERE contains(page.tags, "outer-only") SORT name ASC`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 3 {
			t.Fatalf("page.tags should match all 3 records on datasets/sales.md, got %+v", res.Rows)
		}

		res, err = exec.Query(context.Background(),
			`TABLE name, length(tags) AS bare_len, length(record.tags) AS rec_len, length(page.tags) AS page_len, length(name) AS name_len FROM RECORDS "item" SORT name ASC`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		byName := map[string]map[string]any{}
		for _, row := range res.Rows {
			byName[row["name"].(string)] = row
		}
		if got := byName["override"]["bare_len"]; got != int64(2) {
			t.Errorf("override bare_len = %#v, want 2", got)
		}
		if got := byName["override"]["rec_len"]; got != int64(2) {
			t.Errorf("override rec_len = %#v, want 2", got)
		}
		if got := byName["override"]["page_len"]; got != int64(1) {
			t.Errorf("override page_len = %#v, want 1", got)
		}
		if got := byName["inherit"]["bare_len"]; got != int64(1) {
			t.Errorf("inherit bare_len = %#v, want 1 (fallback to page)", got)
		}
		if got := byName["inherit"]["rec_len"]; got != nil {
			t.Errorf("inherit rec_len = %#v, want nil", got)
		}
		if got := byName["explicit-null"]["bare_len"]; got != nil {
			t.Errorf("explicit-null bare_len = %#v, want nil (must not inherit page)", got)
		}
		if got := byName["orphan"]["bare_len"]; got != int64(1) {
			t.Errorf("orphan bare_len = %#v, want 1", got)
		}
		if got := byName["orphan"]["name_len"]; got != int64(6) {
			t.Errorf("orphan name_len = %#v, want 6", got)
		}
	})
}

func TestIntegration_ContainsAndLengthInRollup(t *testing.T) {
	db := setupFunctionContextDB(t)
	defer db.Close()
	exec := NewExecutor(db)

	t.Run("contains and length inside rollup evaluate against target page", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE rollup(related-notes, length(tags)) AS tag_counts, rollup(related-notes, contains(tags, "sql")) AS has_sql FROM "datasets/sales.md"`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(res.Rows))
		}
		counts, ok := res.Rows[0]["tag_counts"].([]any)
		if !ok || len(counts) != 2 {
			t.Fatalf("tag_counts = %#v, want 2 elements", res.Rows[0]["tag_counts"])
		}
		sum := 0.0
		for _, c := range counts {
			sum += c.(float64)
		}
		// cleaning has 2 tags, blending has 1 tag (outer sales has 1 tag, so outer bug gave [1,1] sum=2).
		if sum != 3 {
			t.Errorf("tag_counts = %v (sum=%v), want [2, 1] (sum=3)", counts, sum)
		}

		hasSQL, ok := res.Rows[0]["has_sql"].([]any)
		if !ok || len(hasSQL) != 2 {
			t.Fatalf("has_sql = %#v, want 2 elements", res.Rows[0]["has_sql"])
		}
		trueCount := 0
		for _, v := range hasSQL {
			if n, ok := v.(float64); ok && n == 1 {
				trueCount++
			}
		}
		if trueCount != 1 {
			t.Errorf("has_sql = %v, want exactly one truthy target (cleaning)", hasSQL)
		}
	})

	t.Run("length and contains wrap rollup output arrays", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE title, length(rollup(related-notes, title)) AS note_count FROM "datasets/" WHERE contains(rollup(related-notes, title), "Blending")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("got %+v, want only Sales", res.Rows)
		}
		if res.Rows[0]["title"] != "Sales" || res.Rows[0]["note_count"] != int64(2) {
			t.Errorf("row = %+v, want Sales with note_count=2", res.Rows[0])
		}
	})

	t.Run("rollup correlates on record path when page has no file_meta row", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE name, rollup(related-notes, title) AS notes FROM RECORDS "item" WHERE name = "orphan"`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(res.Rows))
		}
		got := rollupValues(t, res.Rows[0], "notes")
		if len(got) != 1 || got[0] != "Cleaning" {
			t.Errorf("orphan notes = %v, want [Cleaning]", got)
		}
	})

	t.Run("rollup target fields do not leak outer FLATTEN binding", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE tags, rollup(related-notes, tags) AS linked_tags FROM "datasets/sales.md" FLATTEN tags`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("got %d rows, want 1", len(res.Rows))
		}
		linked := rollupValues(t, res.Rows[0], "linked_tags")
		for _, v := range linked {
			if v == "outer-only" {
				t.Fatalf("rollup leaked outer FLATTEN tag: %v", linked)
			}
		}
	})
}

func TestIntegration_ContainsAndLengthWithFlatten(t *testing.T) {
	db := setupFunctionContextDB(t)
	defer db.Close()
	exec := NewExecutor(db)

	t.Run("contains and length on flattened object subfields", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE entries.actor, length(entries.tags) AS n FROM "events/mixed.md" FLATTEN entries WHERE contains(entries.tags, "go")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 {
			t.Fatalf("got %+v, want 1 row (alice)", res.Rows)
		}
		if res.Rows[0]["entries.actor"] != "alice" || res.Rows[0]["n"] != int64(2) {
			t.Errorf("row = %+v, want actor=alice n=2", res.Rows[0])
		}
	})

	t.Run("SELECT-only expression referencing flatten subfield adds object guard", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE length(entries.tags) AS n FROM "events/mixed.md" FLATTEN entries`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 2 {
			t.Fatalf("got %+v, want 2 object rows (non-object entry excluded)", res.Rows)
		}
		sum := res.Rows[0]["n"].(int64) + res.Rows[1]["n"].(int64)
		if sum != 3 {
			t.Errorf("rows = %+v, want lengths 2 and 1 (sum=3)", res.Rows)
		}
	})

	t.Run("contains and length on flattened array elements", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE length(matrix) AS n FROM "events/mixed.md" FLATTEN matrix WHERE contains(matrix, "b")`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 1 || res.Rows[0]["n"] != int64(2) {
			t.Fatalf("got %+v, want single row with n=2", res.Rows)
		}
	})

	t.Run("length on flattened string elements", func(t *testing.T) {
		res, err := exec.Query(context.Background(),
			`TABLE tags, length(tags) AS n FROM "events/mixed.md" FLATTEN tags SORT tags ASC`, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Rows) != 2 {
			t.Fatalf("got %+v, want 2 rows", res.Rows)
		}
		if res.Rows[0]["tags"] != "alpha" || res.Rows[0]["n"] != int64(5) {
			t.Errorf("row[0] = %+v, want alpha len 5", res.Rows[0])
		}
		if res.Rows[1]["tags"] != "beta" || res.Rows[1]["n"] != int64(4) {
			t.Errorf("row[1] = %+v, want beta len 4", res.Rows[1])
		}
	})
}

func TestIntegration_ContainsAndLengthOnImplicitAndComputedExprs(t *testing.T) {
	db := setupFunctionContextDB(t)
	defer db.Close()
	exec := NewExecutor(db)

	res, err := exec.Query(context.Background(),
		`TABLE length(_path) AS path_len, length(lower(title)) AS title_len, length("[1,2]") AS lit_len, length(default(tags, fallback_tags)) AS dyn_arr_len, length(default(missing_field, "hello")) AS dyn_str_len, contains(default(tags, fallback_tags), "b") AS dyn_has_b, contains(default(missing_field, "not-json"), "x") AS dyn_non_json, contains(_path, "revenue") AS implicit_contains FROM "datasets/revenue.md"`, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(res.Rows))
	}
	row := res.Rows[0]
	if row["path_len"] != int64(len("datasets/revenue.md")) {
		t.Errorf("path_len = %#v, want %d", row["path_len"], len("datasets/revenue.md"))
	}
	if row["title_len"] != int64(len("revenue")) {
		t.Errorf("title_len = %#v, want %d", row["title_len"], len("revenue"))
	}
	if row["lit_len"] != int64(5) {
		t.Errorf("lit_len = %#v, want 5", row["lit_len"])
	}
	if row["dyn_arr_len"] != int64(3) {
		t.Errorf("dyn_arr_len = %#v, want 3", row["dyn_arr_len"])
	}
	if row["dyn_str_len"] != int64(5) {
		t.Errorf("dyn_str_len = %#v, want 5", row["dyn_str_len"])
	}
	if row["dyn_has_b"] != int64(1) {
		t.Errorf("dyn_has_b = %#v, want 1", row["dyn_has_b"])
	}
	if row["dyn_non_json"] != int64(0) {
		t.Errorf("dyn_non_json = %#v, want 0", row["dyn_non_json"])
	}
	if row["implicit_contains"] != int64(0) {
		t.Errorf("implicit_contains = %#v, want 0", row["implicit_contains"])
	}

	// Implicit record field _kind should also work with length().
	res, err = exec.Query(context.Background(),
		`TABLE length(_kind) AS kind_len FROM RECORDS "item" WHERE name = "orphan"`, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rows) != 1 || res.Rows[0]["kind_len"] != int64(len("item")) {
		t.Fatalf("kind_len rows = %+v, want %d", res.Rows, len("item"))
	}
}

func TestCompileClaimsContainsLengthAndRollup(t *testing.T) {
	plan, err := ParseQuery(`TABLE length(tags) AS n, rollup(cites, title) AS refs FROM CLAIMS WHERE contains(tags, "verified")`)
	if err != nil {
		t.Fatal(err)
	}
	sqlStr, _, err := CompileSQL(plan)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"json_type(provenance.json, '$.tags')",
		"json_each(provenance.json, '$.tags')",
		"_rl.source = provenance.path",
	} {
		if !contains(sqlStr, want) {
			t.Errorf("sql = %q, missing %q", sqlStr, want)
		}
	}
}
