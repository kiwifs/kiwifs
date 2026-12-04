package markdown

import (
	"strings"
	"testing"
)

func TestSplitSectionsIgnoresFencedCodeBlocks(t *testing.T) {
	doc := strings.Join([]string{
		"# Setup",
		"",
		"Run the script:",
		"",
		"```bash",
		"# Install dependencies",
		"## Not a markdown heading",
		"echo ok",
		"```",
		"",
		"~~~markdown",
		"# Quoted title",
		"~~~",
		"",
		"````markdown",
		"```bash",
		"# Nested comment inside 4-backtick fence",
		"```",
		"````",
		"",
		"## Next Step",
		"",
		"Done.",
	}, "\n")

	sections := SplitSections([]byte(doc))
	if len(sections) != 2 {
		t.Fatalf("got %d sections, want 2: %+v", len(sections), sections)
	}
	if sections[0].Heading != "Setup" || sections[0].Level != 1 {
		t.Fatalf("first section = %+v, want Setup level 1", sections[0])
	}
	if sections[0].LineStart != 0 || sections[0].LineEnd != 19 {
		t.Fatalf("first section bounds = (%d, %d), want (0, 19)", sections[0].LineStart, sections[0].LineEnd)
	}
	for _, needle := range []string{
		"# Install dependencies",
		"## Not a markdown heading",
		"# Quoted title",
		"# Nested comment inside 4-backtick fence",
	} {
		if !strings.Contains(sections[0].Content, needle) {
			t.Errorf("first section content missing %q:\n%s", needle, sections[0].Content)
		}
	}
	if sections[1].Heading != "Next Step" || sections[1].Level != 2 || sections[1].Content != "Done." {
		t.Fatalf("second section = %+v", sections[1])
	}
	if sections[1].LineStart != 20 || sections[1].LineEnd != 22 {
		t.Fatalf("second section bounds = (%d, %d), want (20, 22)", sections[1].LineStart, sections[1].LineEnd)
	}
}

func TestSplitSectionsIgnoresInvalidATXHeadings(t *testing.T) {
	doc := strings.Join([]string{
		"# Valid",
		"####### Seven hashes",
		"#nospace",
		"###### Six hashes",
		"Body",
	}, "\n")

	sections := SplitSections([]byte(doc))
	if len(sections) != 2 {
		t.Fatalf("got %d sections, want 2: %+v", len(sections), sections)
	}
	if !strings.Contains(sections[0].Content, "####### Seven hashes") ||
		!strings.Contains(sections[0].Content, "#nospace") {
		t.Fatalf("unexpected content in first section: %q", sections[0].Content)
	}
	if sections[1].Heading != "Six hashes" || sections[1].Level != 6 {
		t.Fatalf("second section = %+v, want level 6", sections[1])
	}
}

func TestExtractSectionAndByIndex(t *testing.T) {
	doc := strings.Join([]string{
		"# Infrastructure Design",
		"## Training",
		"```sh",
		"# setup script",
		"```",
		"# Other Parent",
		"## Training",
		"Other training body",
		"## Training Deep Networks",
		"Detailed body",
	}, "\n")

	sec, err := ExtractSection([]byte(doc), "training")
	if err != nil {
		t.Fatalf("exact match: %v", err)
	}
	if !strings.Contains(sec.Content, "# setup script") {
		t.Fatalf("expected fenced comment preserved in Training section, got %q", sec.Content)
	}

	sec, err = ExtractSection([]byte(doc), "Other Parent > Training")
	if err != nil {
		t.Fatalf("hierarchical match: %v", err)
	}
	if sec.Content != "Other training body" {
		t.Fatalf("hierarchical content = %q, want %q", sec.Content, "Other training body")
	}

	sec, err = ExtractSection([]byte(doc), "Deep Networks")
	if err != nil {
		t.Fatalf("partial match: %v", err)
	}
	if sec.Heading != "Training Deep Networks" {
		t.Fatalf("partial heading = %q", sec.Heading)
	}

	if _, err := ExtractSection([]byte(doc), "Missing"); err == nil {
		t.Fatal("expected error for missing heading")
	}
	if _, err := ExtractSection([]byte(doc), "Other Parent > Missing"); err == nil {
		t.Fatal("expected error for missing child heading")
	}

	byIdx, err := ExtractSectionByIndex([]byte(doc), 1)
	if err != nil {
		t.Fatalf("index 1: %v", err)
	}
	if byIdx.Heading != "Training" {
		t.Fatalf("index 1 heading = %q", byIdx.Heading)
	}
	if _, err := ExtractSectionByIndex([]byte(doc), -1); err == nil {
		t.Fatal("expected error for negative index")
	}
	if _, err := ExtractSectionByIndex([]byte(doc), 99); err == nil {
		t.Fatal("expected error for out-of-range index")
	}
}
