package dataview

import (
	"strings"
	"testing"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extast "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/parser"
)

func TestMarkdownTableCells(t *testing.T) {
	for _, title := range []string{"note", "note|status"} {
		for _, value := range []string{"plain", "a|b", "a\nb", "a\rb", "a\r\nb", "a\\|b", "a\\\\|b", "東京|大阪"} {
			t.Run(title+"/"+value, func(t *testing.T) {
				result := &QueryResult{Columns: []string{title, "rank"}, Rows: []map[string]any{{title: value, "rank": 7}}}
				out := Render(result, "table")
				if strings.Count(out, "\n") != 3 || strings.Contains(out, "\r") {
					t.Fatalf("unexpected line break in %q", out)
				}
				doc := parser.New(parser.WithExtensions(extension.TableParser)).Parse([]byte(out))
				table, ok := doc.FirstChild().(*extast.Table)
				if !ok || table.ChildCount() != 2 || table.FirstChild().ChildCount() != 2 || table.LastChild().ChildCount() != 1 || table.LastChild().FirstChild().ChildCount() != 2 {
					t.Fatalf("broken table: %q", out)
				}
				text, ok := table.LastChild().FirstChild().LastChild().FirstChild().(*ast.Text)
				if !ok || text.Value.Value([]byte(out)) != "7" {
					t.Fatalf("lost the rank in %q", out)
				}
			})
		}
	}
}

func TestGroupedTableBreaksStayInCells(t *testing.T) {
	result := &QueryResult{Columns: []string{"note"}, Groups: []GroupResult{{Key: "open", Count: 1, Rows: []map[string]any{{"note": "first\r\nsecond"}}}}}
	out := Render(result, "table")
	if !strings.Contains(out, "| first<br>second |") {
		t.Fatalf("grouped row: %q", out)
	}
}
