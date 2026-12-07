package importer

import (
	"strings"
	"testing"
)

func TestRedactDSN(t *testing.T) {
	for in, want := range map[string]string{
		"postgres://kiwi:s3cret@db:5432/app?sslmode=disable": "postgres://kiwi:xxxxx@db:5432/app?sslmode=disable",
		"mongodb+srv://u:p%40ss@cluster0.example.net/db":     "mongodb+srv://u:xxxxx@cluster0.example.net/db",
		"sqlserver://h:1433?database=d&password=s3cret":      "sqlserver://h:1433?database=d&password=xxxxx",
		"kiwi:s3cret@tcp(db:3306)/app":                       "kiwi:xxxxx@tcp(db:3306)/app",
		"host=db user=kiwi password=s3cret dbname=app":       "host=db user=kiwi password=xxxxx dbname=app",
		"host=db password='s 3cret' dbname=app":              "host=db password=xxxxx dbname=app",
		"postgres://db:5432/app":                             "postgres://db:5432/app",
		"/data/app.db":                                       "/data/app.db",
	} {
		got := RedactDSN(in)
		if got != want {
			t.Errorf("RedactDSN(%q) = %q, want %q", in, got, want)
		}
		if strings.Contains(got, "s3cret") || strings.Contains(got, "p%40ss") {
			t.Errorf("RedactDSN(%q) leaked the password", in)
		}
	}
}

func TestRestoreRedacted(t *testing.T) {
	stored := "postgres://kiwi:s3cret@db:5432/app"
	if got := RestoreRedacted(RedactDSN(stored), stored); got != stored {
		t.Errorf("round trip lost the stored password: %q", got)
	}
	moved := "postgres://kiwi:xxxxx@attacker.example:5432/app"
	if got := RestoreRedacted(moved, stored); got != moved {
		t.Errorf("stored password was attached to a different host: %q", got)
	}
	changed := "postgres://kiwi:newpass@db:5432/app"
	if got := RestoreRedacted(changed, stored); got != changed {
		t.Errorf("a new password was dropped: %q", got)
	}
}
