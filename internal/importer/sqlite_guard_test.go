package importer

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestSQLiteSourceIsReadOnlyAndCannotAttach(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY, name TEXT); INSERT INTO t VALUES (1, 'a;b')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	other := filepath.Join(t.TempDir(), "other.db")
	written := filepath.Join(t.TempDir(), "written.db")
	for _, q := range []string{
		"ATTACH DATABASE '" + other + "' AS o",
		"VACUUM INTO '" + written + "'",
		"SELECT 1; ATTACH DATABASE '" + other + "' AS o",
		"DELETE FROM t",
		"PRAGMA query_only = 0",
	} {
		if src, err := NewSQLiteSource(dbPath, "t", q); err == nil {
			src.Close()
			t.Errorf("query %q was accepted", q)
		}
	}

	// A SELECT can still call functions; make sure nothing escapes the
	// read-only connection even if the statement check is bypassed.
	src, err := NewSQLiteSource(dbPath, "t", "")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	ctx := context.Background()
	if _, err := src.conn.ExecContext(ctx, "ATTACH DATABASE '"+other+"' AS o"); err == nil {
		t.Error("ATTACH succeeded on the import connection")
	}
	if _, err := src.conn.ExecContext(ctx, "VACUUM INTO '"+written+"'"); err == nil {
		t.Error("VACUUM INTO succeeded on the import connection")
	}
	if _, err := src.conn.ExecContext(ctx, "INSERT INTO t VALUES (2, 'x')"); err == nil {
		t.Error("write succeeded on the import connection")
	}
	for _, p := range []string{other, written} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s was created", p)
		}
	}

	recs, errs := src.Stream(ctx)
	n := 0
	for range recs {
		n++
	}
	if err := <-errs; err != nil || n != 1 {
		t.Fatalf("table import: %d records, %v", n, err)
	}

	sel, err := NewSQLiteSource(dbPath, "t", "  select id, name from t where id = 1;\n")
	if err != nil {
		t.Fatalf("plain SELECT refused: %v", err)
	}
	sel.Close()
}
