package search

import "testing"

func TestLikePrefixIsLiteral(t *testing.T) {
	s := newTestSQLite(t)
	for _, p := range []string{"team_a/x.md", "teamXa/x.md", "50%/x.md", "500/x.md", `back\slash/x.md`} {
		if err := s.IndexMeta(ctxBG, p, []byte("---\ntitle: T\n---\n# T\n")); err != nil {
			t.Fatal(err)
		}
	}
	for prefix, want := range map[string]string{
		"team_a/":     "team_a/x.md",
		"50%/":        "50%/x.md",
		`back\slash/`: `back\slash/x.md`,
	} {
		pages, err := s.ListPageTitles(ctxBG, prefix)
		if err != nil {
			t.Fatal(err)
		}
		if len(pages) != 1 || pages[0].Path != want {
			t.Errorf("prefix %q matched %+v, want only %s", prefix, pages, want)
		}
	}
}
