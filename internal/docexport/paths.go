package docexport

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kiwifs/kiwifs/internal/storage"
)

// CleanInputPath returns the export path as a clean root-relative path, or an
// error when it names a hidden path or resolves (through symlinks) outside
// root. Exporters join InputPath onto root directly, so callers that take the
// path from a request must pass it through here first.
func CleanInputPath(root, p string) (string, error) {
	abs, err := storage.GuardPath(root, p)
	if err != nil {
		return "", err
	}
	if _, err := storage.ResolveInRoot(root, p); err != nil {
		return "", err
	}
	rel, err := filepath.Rel(root, abs)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

// resolveExportFile resolves a bibliography or CSL path (relative to root,
// or absolute) and refuses anything that really lives outside root, or in a
// dot-directory other than .kiwi/references. Pandoc reads whatever path it
// is given, so a request must not be able to name a file elsewhere.
func resolveExportFile(root, p string) (string, error) {
	if !filepath.IsAbs(p) {
		p = filepath.Join(root, p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", fmt.Errorf("%s: not found", filepath.Base(p))
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s: must be inside the knowledge base", filepath.Base(p))
	}
	rel = filepath.ToSlash(rel)
	if strings.HasPrefix(rel, ".kiwi/references/") {
		return real, nil
	}
	for _, seg := range strings.Split(rel, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", fmt.Errorf("%s: must not be in a hidden directory", filepath.Base(p))
		}
	}
	return real, nil
}
