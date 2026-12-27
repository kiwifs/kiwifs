package importer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func streamYAML(t *testing.T, filename, content string) ([]Record, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), filename)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write yaml: %v", err)
	}
	src, err := NewYAML(path)
	if err != nil {
		t.Fatalf("NewYAML: %v", err)
	}
	defer src.Close()

	recCh, errCh := src.Stream(context.Background())
	var recs []Record
	for r := range recCh {
		recs = append(recs, r)
	}
	return recs, <-errCh
}

func TestYAMLSourceEmptyAndNullInputsProduceNoRecords(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"empty_file", ""},
		{"comments_only", "# nothing here\n   \n"},
		{"null_scalar", "null\n"},
		{"tilde_null", "~\n"},
		{"empty_sequence", "[]\n"},
		{"utf8_bom_empty_sequence", "\xEF\xBB\xBF[]\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recs, err := streamYAML(t, "empty.yaml", tc.content)
			if err != nil {
				t.Fatalf("unexpected error for %s: %v", tc.name, err)
			}
			if len(recs) != 0 {
				t.Fatalf("got %d records (%+v), want 0", len(recs), recs)
			}
		})
	}
}

func TestYAMLSourceMultiDocumentStream(t *testing.T) {
	content := "\xEF\xBB\xBF# header comment\n---\nnull\n---\nid: doc-1\nname: Alice\n---\n- id: doc-2\n  name: Bob\n- id: doc-3\n  name: Carol\n---\n"
	recs, err := streamYAML(t, "multi.YAML", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(recs) != 3 {
		t.Fatalf("got %d records, want 3", len(recs))
	}
	want := []struct {
		pk   string
		name string
	}{
		{"doc-1", "Alice"},
		{"doc-2", "Bob"},
		{"doc-3", "Carol"},
	}
	for i, w := range want {
		if recs[i].Table != "multi" {
			t.Errorf("rec[%d].Table = %q, want %q", i, recs[i].Table, "multi")
		}
		if recs[i].PrimaryKey != w.pk {
			t.Errorf("rec[%d].PrimaryKey = %q, want %q", i, recs[i].PrimaryKey, w.pk)
		}
		if recs[i].Fields["name"] != w.name {
			t.Errorf("rec[%d].Fields[name] = %v, want %q", i, recs[i].Fields["name"], w.name)
		}
	}
}

func TestYAMLSourceNestedWrapperOrderIsDeterministic(t *testing.T) {
	content := `first_group:
  - name: Alpha
  - name: Beta
second_group:
  - name: Gamma
`
	for iter := 0; iter < 20; iter++ {
		recs, err := streamYAML(t, "wrapped.yml", content)
		if err != nil {
			t.Fatalf("iter %d: unexpected error: %v", iter, err)
		}
		if len(recs) != 2 || recs[0].Fields["name"] != "Alpha" || recs[1].Fields["name"] != "Beta" {
			t.Fatalf("iter %d: got %+v, want [Alpha, Beta] in document key order", iter, recs)
		}
	}
}

func TestYAMLSourceSingleObjectWithEmptyOrScalarListAndAliases(t *testing.T) {
	content := `name: Solo
tags:
  - go
  - yaml
notes: []
`
	recs, err := streamYAML(t, "solo.yaml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(recs) != 1 || recs[0].Fields["name"] != "Solo" {
		t.Fatalf("got %+v, want single Solo record", recs)
	}

	aliasContent := `- &tpl
  role: engineer
  name: Dana
- *tpl
`
	aliasRecs, err := streamYAML(t, "aliases.yaml", aliasContent)
	if err != nil {
		t.Fatalf("alias yaml error: %v", err)
	}
	if len(aliasRecs) != 2 || aliasRecs[1].Fields["name"] != "Dana" {
		t.Fatalf("alias records = %+v, want 2 Dana records", aliasRecs)
	}
}

func TestYAMLSourcePrimaryKeyFallbackOnNilOrEmptyID(t *testing.T) {
	content := `- id: null
  _id: fallback-1
  name: A
- id: ""
  _id: "   "
  name: B
- id: explicit-3
  _id: ignored
  name: C
`
	recs, err := streamYAML(t, "pks.yaml", content)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantPKs := []string{"fallback-1", "1", "explicit-3"}
	if len(recs) != len(wantPKs) {
		t.Fatalf("got %d records, want %d", len(recs), len(wantPKs))
	}
	for i, want := range wantPKs {
		if recs[i].PrimaryKey != want {
			t.Errorf("rec[%d].PrimaryKey = %q, want %q", i, recs[i].PrimaryKey, want)
		}
	}
}

func TestYAMLSourceRejectsInvalidRootsAndSequenceElements(t *testing.T) {
	cases := []struct {
		name    string
		content string
	}{
		{"scalar_root", "\"just a string\"\n"},
		{"scalar_sequence", "- 1\n- 2\n"},
		{"null_sequence_element", "- name: Alice\n- null\n"},
		{"invalid_syntax", ":\n  - [\n"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recs, err := streamYAML(t, "bad.yaml", tc.content)
			if err == nil {
				t.Fatalf("expected error for %s, got %d records (%+v)", tc.name, len(recs), recs)
			}
		})
	}
}
