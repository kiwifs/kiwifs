package markdown

import (
	"strings"
	"testing"
)

func TestSplitSectionContentBoundaries(t *testing.T) {
	for _, nl := range []string{"\n", "\r\n"} {
		body := strings.Join([]string{"Preamble", "# Empty", "## Code", "", "  text", "~~~", "# quoted", "~~~", "end   ", "", "# Last"}, nl)
		sections := SplitSections([]byte(body))
		if len(sections) != 3 {
			t.Fatalf("got %d sections", len(sections))
		}
		want := strings.Join([]string{"text", "~~~", "# quoted", "~~~", "end"}, nl)
		for i, tc := range []struct {
			start, end int
			content    string
		}{{1, 1, ""}, {2, 9, want}, {10, 10, ""}} {
			got := sections[i]
			if got.LineStart != tc.start || got.LineEnd != tc.end || got.Content != tc.content {
				t.Errorf("section %d = %+v, want %+v", i, got, tc)
			}
		}
	}
}

func BenchmarkSplitSectionsLongBody(b *testing.B) {
	doc := []byte("# Log\n" + strings.Repeat("2026-04-01 Daily status update\n", 4096))
	b.ReportAllocs()
	b.SetBytes(int64(len(doc)))
	for b.Loop() {
		if len(SplitSections(doc)) != 1 {
			b.Fatal("missing section")
		}
	}
}
