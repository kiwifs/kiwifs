package exporter

import (
	"bytes"
	"encoding/csv"
	"reflect"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/storage"
)

func TestExportCSVNestedFields(t *testing.T) {
	store := testStore(t)
	writeFile(t, store, "team.md", `---
owner:
  name: Ana
  scores: [0, 1]
items:
  - id: 2
published: false
---
# Team
`)
	for _, tc := range []struct {
		name          string
		columns, want []string
	}{
		{"explicit", []string{"owner.name", "owner.scores", "items", "owner.missing", "published"}, []string{"team.md", "Ana", "0, 1", `{"id":2}`, "", "false"}},
		{"auto", nil, []string{"team.md", `{"id":2}`, `{"name":"Ana","scores":[0,1]}`, "false"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := readCSVExport(t, store, tc.columns)
			if !reflect.DeepEqual(rows[1], tc.want) {
				t.Fatalf("got %q, want %q", rows[1], tc.want)
			}
		})
	}
}

func TestCSVAutoColumnsUseLiteralKeys(t *testing.T) {
	store := testStore(t)
	writeFile(t, store, "a.md", "---\nowner.name: Jo\nowner:\n  name: Ana\n---\n")
	writeFile(t, store, "b.md", "---\nowner:\n  name: Bob\n---\n")
	rows := readCSVExport(t, store, nil)
	want := [][]string{{"path", "owner", "owner.name"}, {"a.md", `{"name":"Ana"}`, "Jo"}, {"b.md", `{"name":"Bob"}`, ""}}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("got %q, want %q", rows, want)
	}
}

func readCSVExport(t *testing.T, store storage.Storage, columns []string) [][]string {
	t.Helper()
	var buf bytes.Buffer
	n, err := Export(t.Context(), store, nil, nil, Options{Format: "csv", Columns: columns, Output: &buf})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || n < 1 || len(rows) != n+1 {
		t.Fatalf("count=%d, rows=%v, err=%v", n, rows, err)
	}
	return rows
}

func TestCSVRejectsUnencodableMap(t *testing.T) {
	store := testStore(t)
	writeFile(t, store, "bad.md", "---\nscores:\n  - value: .nan\n---\n")
	for _, columns := range [][]string{nil, {"scores"}} {
		var buf bytes.Buffer
		n, err := Export(t.Context(), store, nil, nil, Options{Format: "csv", Columns: columns, Output: &buf})
		if n != 0 || err == nil || !strings.Contains(err.Error(), "bad.md") || !strings.Contains(err.Error(), "scores") {
			t.Errorf("columns=%v, count=%d, error=%v", columns, n, err)
		}
	}
}
