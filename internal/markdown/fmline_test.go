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
