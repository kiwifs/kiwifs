package importer

import (
	"os"
	"path/filepath"
	"strings"
)

// sourceEntry reports whether a folder walk should use path. Hidden entries
// are left out, and so is anything that isn't a regular file or directory:
// a symlink in the source folder would otherwise pull a file from elsewhere
// on the server into the knowledge base. For a skipped directory it returns
// filepath.SkipDir.
func sourceEntry(root, path string, info os.FileInfo) (bool, error) {
	hidden := path != root && strings.HasPrefix(info.Name(), ".")
	if info.IsDir() {
		if hidden {
			return false, filepath.SkipDir
		}
		return true, nil
	}
	return !hidden && info.Mode().IsRegular(), nil
}
