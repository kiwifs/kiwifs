package dataview

import "testing"

func TestLiteralSourcePaths(t *testing.T) {
	db := setupRecordsDB(t)
	defer db.Close()
	for _, path := range []string{"team_a/1.md", "teamXa/2.md", "50%/1.md", "500/2.md", "v!_/1.md", "v!a/2.md", "v_/3.md"} {
		if _, err := db.Exec(`INSERT INTO file_meta VALUES (?, '{"name":"Note"}','[{"text":"todo","completed":false}]','2026-04-01')`, path); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO page_records VALUES (?,0,'notes',0,'{"name":"Note"}')`, path); err != nil {
			t.Fatal(err)
		}
	}
	exec := NewExecutor(db)
	for _, tc := range []struct {
		q string
		n int
	}{
		{`TABLE name FROM "team_a/"`, 1},
		{`TASK FROM "50%/"`, 1},
		{`TABLE name FROM RECORDS "notes" IN "v!_/"`, 1},
		{`TABLE name FROM "TEAM_" WHERE name LIKE "N%"`, 1},
		{`TABLE name FROM "team" WHERE name LIKE "N_te"`, 2},
	} {
		t.Run(tc.q, func(t *testing.T) {
			result, err := exec.Query(t.Context(), tc.q, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Rows) != tc.n {
				t.Fatalf("got %d rows, want %d: %v", len(result.Rows), tc.n, result.Rows)
			}
		})
	}
}
