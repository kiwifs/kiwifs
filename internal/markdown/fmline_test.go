package markdown

import "testing"

func TestLintFrontmatterYAMLLine(t *testing.T) {
	content := []byte("---\ntitle: ok\nstatus: draft\nname: `bad`\n---\n\nbody\n")
	for _, is := range LintMarkdown(content) {
		if is.Rule == "frontmatter-yaml-invalid" {
			t.Logf("%d %s", is.Line, is.Message)
			if is.Line != 4 {
				t.Fatalf("line = %d, want 4", is.Line)
			}
			return
		}
	}
	t.Fatal("no frontmatter-yaml-invalid issue")
}

func TestLintFrontmatterYAMLLineCases(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    int
	}{
		{"first line backtick", "---\ntitle: `x`\n---\n", 2},
		{"first line bold", "---\ntitle: **x\n---\n", 2},
		{"first line colon", "---\ntitle: a: b\n---\n", 2},
		{"parser error zero-based", "---\na: 1\nb: 2\ntitle: \"x\" y\n---\n", 4},
		{"unclosed bracket", "---\na: 1\nb: [1, 2\n---\n", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, is := range LintMarkdown([]byte(c.content)) {
				if is.Rule == "frontmatter-yaml-invalid" {
					if is.Line != c.want {
						t.Fatalf("line = %d, want %d (%s)", is.Line, c.want, is.Message)
					}
					return
				}
			}
			t.Fatal("no frontmatter-yaml-invalid issue")
		})
	}
}
