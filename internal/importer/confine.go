package importer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ErrPathOutsideRoot = errors.New("path must be inside the knowledge base and not under a dot-directory")

// ResolveWithinRoot resolves p (relative paths are taken from root) to a real
// path inside root, following symlinks. Anything outside root, or under a
// dot-directory such as .kiwi or .git, is refused: import sources reached over
// the API or served MCP must not be able to read arbitrary server files.
func ResolveWithinRoot(root, p string) (string, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	rootReal, err := filepath.EvalSymlinks(rootAbs)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(rootAbs, p)
	}
	p = filepath.Clean(p)
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		// Only say whether a path exists when it would have been allowed.
		if errors.Is(err, os.ErrNotExist) && (insideVisible(rootAbs, p) || insideVisible(rootReal, p)) {
			return "", fmt.Errorf("%s: no such file or directory", p)
		}
		return "", ErrPathOutsideRoot
	}
	if !insideVisible(rootReal, real) {
		return "", ErrPathOutsideRoot
	}
	return real, nil
}

func insideVisible(base, target string) bool {
	rel, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if part == ".." || strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
