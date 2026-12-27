package versioning

import (
	"path"
	"strconv"
	"strings"
)

// RelPath turns a knowledge-base path into the repo-relative form git and
// the index expect. The API documents paths with a leading "/", but as a
// git pathspec "/notes/a.md" is filesystem-absolute and fails `git add`.
func RelPath(p string) string {
	if p == "" {
		return ""
	}
	return strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(p, "\\", "/")), "/")
}

func relPaths(ps []string) []string {
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		if r := RelPath(p); r != "" {
			out = append(out, r)
		}
	}
	return out
}

// UnquotePath returns the real path for a path field printed by git without
// -z. Git wraps a name that has non-ASCII bytes, quotes, backslashes or
// control characters in double quotes and escapes those bytes C-style
// ("caf\303\251.md"); Go string literals use the same escapes.
func UnquotePath(field string) string {
	if !strings.HasPrefix(field, `"`) {
		return field
	}
	if path, err := strconv.Unquote(field); err == nil {
		return path
	}
	return field
}

// NumstatLines splits the output of `git log --numstat -z` into the lines the
// plain output would have: commit headers and "added\tdeleted\tpath". With -z
// paths are not quoted, and a rename comes as "added\tdeleted\t" followed by
// the old and the new path as separate fields, so it is reported under the
// new path instead of git's "docs/{a.md => b.md}" form.
func NumstatLines(out []byte) []string {
	fields := strings.Split(string(out), "\x00")
	var lines []string
	for i := 0; i < len(fields); i++ {
		field := strings.TrimPrefix(fields[i], "\n")
		if field == "" {
			continue
		}
		if strings.Count(field, "\t") == 2 && strings.HasSuffix(field, "\t") && i+2 < len(fields) {
			field += fields[i+2]
			i += 2
		}
		lines = append(lines, field)
	}
	return lines
}
