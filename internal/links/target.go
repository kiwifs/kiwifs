package links

import (
	"io/fs"
	"strings"
)

// WikiTarget is the part of a wiki link before its optional |label.
// An empty Space means the page uses the usual local resolution rules.
type WikiTarget struct {
	Space   string
	Page    string
	Heading string
}

// ParseWikiTarget splits an extracted target without consulting the space
// registry. Creating a space must never change how existing links parse.
// The bool is false for malformed qualified targets, which must not fall
// through to a local match.
func ParseWikiTarget(raw string) (WikiTarget, bool) {
	raw = strings.TrimSpace(raw)
	var target WikiTarget
	if rest, ok := strings.CutPrefix(raw, "space:"); ok {
		// Reserve only space:name/path. A page named space:notes is local,
		// and /space:name/path escapes a literal directory at the root.
		if name, path, qualified := strings.Cut(rest, "/"); qualified {
			if name == "" || name == "." || name == ".." || name != strings.TrimSpace(name) ||
				strings.ContainsAny(name, "#\\") {
				return WikiTarget{}, false
			}
			target.Space = name
			raw = path
		}
	}
	page, heading, _ := strings.Cut(raw, "#")
	target.Page = strings.TrimSpace(page)
	target.Heading = heading
	// Do not clean a qualified path into a different target.
	if target.Space != "" && (target.Page == "." || !fs.ValidPath(target.Page) || strings.Contains(target.Page, `\`)) {
		return WikiTarget{}, false
	}
	return target, true
}
