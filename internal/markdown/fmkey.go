package markdown

import (
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var topLevelKey = regexp.MustCompile(`^("[^"]*"|'[^']*'|[^\s#:'"-][^:]*?)\s*:(\s|$)`)

type fmEntry struct {
	key        string
	start, end int // frontmatter-relative lines, 1-based, inclusive
	text       string
}

func frontmatterEntries(fm []byte) []fmEntry {
	lines := strings.Split(strings.ReplaceAll(string(fm), "\r\n", "\n"), "\n")
	var entries []fmEntry
	for i, line := range lines {
		if m := topLevelKey.FindStringSubmatch(line); m != nil {
			if n := len(entries); n > 0 {
				entries[n-1].end = i
			}
			entries = append(entries, fmEntry{key: strings.Trim(m[1], `"'`), start: i + 1})
		}
	}
	for i := range entries {
		if i == len(entries)-1 {
			entries[i].end = len(lines)
		}
		entries[i].text = strings.Join(lines[entries[i].start-1:entries[i].end], "\n")
	}
	return entries
}

// yamlErrorKey names the top-level frontmatter key a parse error belongs to,
// with the frontmatter-relative line that key starts on. fmLine is the line
// from the error, or 0 when yaml.v3 gave none; then each entry is parsed on
// its own and the first that fails is blamed. Returns "" when no single key
// can be pinned down.
func yamlErrorKey(fm []byte, fmLine int) (string, int) {
	entries := frontmatterEntries(fm)
	if fmLine > 0 {
		for _, e := range entries {
			if fmLine >= e.start && fmLine <= e.end {
				return e.key, e.start
			}
		}
		return "", 0
	}
	for _, e := range entries {
		var v map[string]any
		if err := yaml.Unmarshal([]byte(e.text), &v); err != nil {
			return e.key, e.start
		}
	}
	return "", 0
}
