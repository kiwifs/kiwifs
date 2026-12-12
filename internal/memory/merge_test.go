package memory

import (
	"strings"
	"testing"
)

func TestInjectMergedFrom_idempotent(t *testing.T) {
	s := `---
title: Auth
---
# Auth
`
	entries := []MergedFromEntry{
		{Type: "episode", ID: "ep-1", Note: "first"},
	}
	out, err := InjectMergedFrom([]byte(s), entries)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "merged-from") {
		t.Fatalf("expected merged-from in output:\n%s", out)
	}
	out2, err := InjectMergedFrom(out, entries)
	if err != nil {
		t.Fatal(err)
	}
	// second inject should not duplicate
	c := strings.Count(string(out2), "ep-1")
	if c != 1 {
		t.Fatalf("expected one ep-1 ref, got %d\n%s", c, out2)
	}
}

func TestInjectMergedFrom_acceptsPathOnly(t *testing.T) {
	b := []byte("---\n---\n# X\n")
	out, err := InjectMergedFrom(b, []MergedFromEntry{{
		Type: "episode",
		Path: "episodes/2026/a.md",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "episodes/2026/a.md") {
		t.Fatalf("expected path: %s", out)
	}
}

func TestInjectMergedFrom_normalizesPathAndNumericID(t *testing.T) {
	t.Run("equivalent path spellings are deduplicated", func(t *testing.T) {
		doc := []byte(`---
title: Summary
merged-from:
  - type: episode
    path: /episodes/2026/a.md
---
# Summary
`)
		out, err := InjectMergedFrom(doc, []MergedFromEntry{
			{Type: "episode", Path: "episodes/2026/a.md"},
			{Type: "episode", Path: "./episodes/2026/a.md"},
			{Type: "episode", Path: `episodes\2026\a.md`},
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != string(doc) {
			t.Fatalf("expected idempotent no-op for equivalent paths, got:\n%s", out)
		}
	})

	t.Run("numeric YAML id in existing merged-from is deduplicated", func(t *testing.T) {
		doc := []byte(`---
title: Summary
merged-from:
  - type: episode
    id: 20260401
---
# Summary
`)
		out, err := InjectMergedFrom(doc, []MergedFromEntry{
			{Type: "episode", ID: "20260401"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if string(out) != string(doc) {
			t.Fatalf("expected numeric id to match string id, got:\n%s", out)
		}
	})

	t.Run("whitespace-only type or target is rejected", func(t *testing.T) {
		doc := []byte("---\n---\n# X\n")
		if _, err := InjectMergedFrom(doc, []MergedFromEntry{{Type: "   ", ID: "ep-1"}}); err == nil {
			t.Fatal("expected error for whitespace-only type")
		}
		if _, err := InjectMergedFrom(doc, []MergedFromEntry{{Type: "episode", ID: "  ", Path: " / "}}); err == nil {
			t.Fatal("expected error for empty id and root-only path")
		}
	})
}
