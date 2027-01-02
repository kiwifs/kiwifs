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

// Reserve the syntax even when a name or path is malformed. A colon
// alone is not enough: space:notes is an ordinary local page.
func splitSpaceTarget(raw string) (name, page string, qualified bool) {
	rest, ok := strings.CutPrefix(raw, "space:")
	if !ok {
		return "", raw, false
	}
	return strings.Cut(rest, "/")
}

// ParseWikiTarget splits an extracted target without consulting the space
// registry. Creating a space must never change how existing links parse.
// The bool is false for malformed qualified targets, which must not fall
// through to a local match.
func ParseWikiTarget(raw string) (WikiTarget, bool) {
	raw = strings.TrimSpace(raw)
	var target WikiTarget
	if name, path, qualified := splitSpaceTarget(raw); qualified {
		if name == "" || name == "." || name == ".." || name != strings.TrimSpace(name) ||
			strings.ContainsAny(name, "#\\") {
			return WikiTarget{}, false
		}
		target.Space = name
		raw = path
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

// LocalWikiTarget returns the key for a local TargetForms index, preserving
// any #heading for the caller. Qualified and malformed targets must never
// fall back to a similarly named local page.
func LocalWikiTarget(raw string) string {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "/space:") {
		return raw[1:]
	}
	if _, _, qualified := splitSpaceTarget(raw); qualified {
		return ""
	}
	return raw
}

// MarkdownPath returns the root-relative filename for a qualified page.
// Unlike local links, a qualified link never searches other directories.
func (t WikiTarget) MarkdownPath() string {
	if strings.HasSuffix(t.Page, ".md") {
		return t.Page
	}
	return t.Page + ".md"
}

// IndexKey keeps the existing case-insensitive local index, but two
// distinct spaces (or pages) may differ only by case. A separate namespace
// also keeps a local Space:Lab/X from colliding with space:Lab/X.
func IndexKey(raw string) string {
	if _, _, qualified := splitSpaceTarget(raw); qualified {
		return "\x01" + raw
	}
	return strings.ToLower(raw)
}
