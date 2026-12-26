package links

import (
	"strings"
)

// RewriteLinks replaces wiki-link targets in content that resolve to oldTarget
// with newTarget. Returns the modified content and whether any changes were made.
// Links inside fenced code blocks (``` / ~~~), indented code blocks, and inline
// code spans are not rewritten, matching Extract's CommonMark code-region rules.
func RewriteLinks(content string, oldTarget string, newTarget string) (string, bool) {
	if oldTarget == "" || newTarget == "" {
		return content, false
	}

	oldForms := targetFormsLower(oldTarget)
	lines := strings.Split(content, "\n")
	changed := false
	inFence := false
	inIndented := false
	var fenceChar byte
	var fenceRunLen int
	prevBlank := true

	for i, line := range lines {
		if inFence {
			if isClosingCodeFence(line, fenceChar, fenceRunLen) {
				inFence = false
				prevBlank = true
			}
			continue
		}
		if inIndented {
			if hasIndentedCodePrefix(line) {
				continue
			}
			if strings.TrimSpace(line) == "" {
				continue
			}
			inIndented = false
		}

		if m := openFenceRe.FindStringSubmatch(line); m != nil {
			marker := m[1]
			info := m[2]
			ch := marker[0]
			runLen := len(marker)
			if ch == '`' && strings.ContainsRune(info, '`') {
				prevBlank = false
			} else {
				inFence = true
				fenceChar = ch
				fenceRunLen = runLen
				prevBlank = true
				continue
			}
		} else if prevBlank && hasIndentedCodePrefix(line) {
			inIndented = true
			continue
		} else {
			prevBlank = strings.TrimSpace(line) == ""
		}

		if prevBlank {
			continue
		}
		newLine := rewriteLinksInLine(line, oldForms, newTarget)
		if newLine != line {
			lines[i] = newLine
			changed = true
		}
	}

	if !changed {
		return content, false
	}
	return strings.Join(lines, "\n"), true
}

func rewriteLinksInLine(line string, oldForms map[string]bool, newTarget string) string {
	segments := splitInlineCode(line)
	changed := false
	for i, seg := range segments {
		if seg.isCode {
			continue
		}
		rewritten := wikiLinkFullRe.ReplaceAllStringFunc(seg.text, func(match string) string {
			sub := wikiLinkFullRe.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			// A case-insensitive match for a local link such as Space:Home/Specs
			// must not also rewrite the qualified space:Home/Specs.
			target := LocalWikiTarget(sub[1])
			// Skip escaped-pipe links (e.g. [[target\|label]] in tables).
			if target == "" || strings.HasSuffix(target, "\\") {
				return match
			}
			page, anchor := target, ""
			if i := strings.IndexByte(target, '#'); i >= 0 {
				page, anchor = target[:i], target[i:]
			}
			if !matchesTarget(strings.TrimSpace(page), oldForms) {
				return match
			}
			changed = true
			if len(sub) >= 3 && sub[2] != "" {
				return "[[" + newTarget + anchor + "|" + sub[2] + "]]"
			}
			return "[[" + newTarget + anchor + "]]"
		})
		segments[i].text = rewritten
	}
	if !changed {
		return line
	}
	var sb strings.Builder
	for _, seg := range segments {
		sb.WriteString(seg.text)
	}
	return sb.String()
}

type lineSegment struct {
	text   string
	isCode bool
}

func splitInlineCode(line string) []lineSegment {
	var segments []lineSegment
	textStart := 0
	i := 0
	for i < len(line) {
		if line[i] != '`' {
			i++
			continue
		}
		openStart := i
		openLen := 0
		for i < len(line) && line[i] == '`' {
			openLen++
			i++
		}
		closeIdx := findClosingBackticks([]byte(line[i:]), openLen)
		if closeIdx < 0 {
			continue
		}
		if openStart > textStart {
			segments = append(segments, lineSegment{text: line[textStart:openStart], isCode: false})
		}
		spanEnd := i + closeIdx + openLen
		segments = append(segments, lineSegment{text: line[openStart:spanEnd], isCode: true})
		i = spanEnd
		textStart = spanEnd
	}
	if textStart < len(line) || len(segments) == 0 {
		segments = append(segments, lineSegment{text: line[textStart:], isCode: false})
	}
	return segments
}

func matchesTarget(target string, forms map[string]bool) bool {
	return forms[strings.ToLower(target)]
}

func targetFormsLower(path string) map[string]bool {
	forms := TargetForms(path)
	m := make(map[string]bool, len(forms))
	for _, f := range forms {
		m[strings.ToLower(f)] = true
	}
	return m
}
