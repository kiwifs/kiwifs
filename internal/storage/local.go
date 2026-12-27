package storage

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/kiwifs/kiwifs/internal/markdown"
)

// ErrPathDenied is returned when a user-supplied path targets a forbidden
// location (path traversal, hidden/internal directories). API handlers
// should map this to HTTP 400 rather than 500.
var ErrPathDenied = errors.New("path denied")

// Local implements Storage over a local directory.
//
// Methods accept context.Context to satisfy the interface but currently
// don't honour it — Go's stdlib file ops aren't cancellable. That's fine
// for a local FS where every op completes in microseconds; the parameter
// is here so a swap to a network-backed Storage doesn't churn callers.
type Local struct {
	root string
}

// NewLocal creates a local storage rooted at the given directory.
// It creates the directory if it doesn't exist.
func NewLocal(root string) (*Local, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}
	if err := os.MkdirAll(abs, 0755); err != nil {
		return nil, fmt.Errorf("create root: %w", err)
	}
	// Resolve symlinks on root itself so guardPath's post-resolution Rel
	// check works correctly (e.g. macOS /var -> /private/var).
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve root symlinks: %w", err)
	}
	return &Local{root: resolved}, nil
}

// hidden returns true for internal dirs that should not be exposed via the
// API. Any leading-dot name is hidden, which already covers .git and .kiwi.
func hidden(name string) bool {
	return strings.HasPrefix(name, ".")
}

func (l *Local) AbsPath(path string) string {
	clean := normalizeUserPath(path)
	return filepath.Join(l.root, filepath.FromSlash(clean))
}

// userEditableKiwiFiles lists .kiwi/ files that are user-facing content
// and should be accessible through the normal file API. Everything else
// under .kiwi/ (config.toml, state/, templates/, etc.) stays blocked.
var userEditableKiwiFiles = map[string]bool{
	".kiwi/rules.md":            true,
	".kiwi/playbook.md":         true,
	".kiwi/slash-commands.toml": true,
}

// GuardPath resolves userPath against root and rejects any result that
// escapes root via ".." or other traversal. It also blocks access to
// internal directories (.git and most of .kiwi/) that must never be
// exposed through the API. User-editable .kiwi files (rules.md,
// playbook.md) are explicitly allowed.
func GuardPath(root, userPath string) (string, error) {
	if err := validatePathChars(userPath); err != nil {
		return "", fmt.Errorf("%w: %v", ErrPathDenied, err)
	}
	clean := normalizeUserPath(userPath)
	abs := filepath.Join(root, filepath.FromSlash(clean))
	rel, err := filepath.Rel(root, abs)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: path traversal denied: %s", ErrPathDenied, userPath)
	}
	if hasHiddenComponent(rel) && !userEditableKiwiFiles[filepath.ToSlash(rel)] {
		return "", fmt.Errorf("%w: access to internal path denied: %s", ErrPathDenied, userPath)
	}
	if isDangerousFile(clean) {
		return "", fmt.Errorf("%w: write to %s is blocked (would alter git behaviour)", ErrPathDenied, filepath.Base(clean))
	}
	return abs, nil
}

// validatePathChars rejects filenames that are unsafe on POSIX or Windows
// filesystems: null bytes, control characters (0x00-0x1F), and individual
// path segments longer than 255 bytes (ext4/APFS limit).
func validatePathChars(p string) error {
	for i := 0; i < len(p); i++ {
		if p[i] == 0 {
			return fmt.Errorf("path contains null byte at position %d", i)
		}
		if p[i] < 0x20 && p[i] != '\t' {
			return fmt.Errorf("path contains control character 0x%02x at position %d", p[i], i)
		}
	}
	for _, seg := range strings.Split(p, "/") {
		if len(seg) > 255 {
			return fmt.Errorf("path segment exceeds 255 bytes: %.40s...", seg)
		}
	}
	return nil
}

// hasHiddenComponent reports whether any segment of a slash-separated
// relative path starts with a dot (e.g. ".git/config", "a/.kiwi/state").
// The lone "." (current directory) is not considered hidden.
func hasHiddenComponent(rel string) bool {
	for _, seg := range strings.Split(filepath.ToSlash(rel), "/") {
		if seg != "." && strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
}

// dangerousBasename blocks files that could silently alter git behaviour
// or server semantics if written by an untrusted agent. .gitattributes
// in particular causes line-ending normalization that drifts ETags.
var dangerousBasenames = map[string]bool{
	".gitattributes": true,
	".gitmodules":    true,
}

func isDangerousFile(userPath string) bool {
	base := filepath.Base(filepath.FromSlash(userPath))
	return dangerousBasenames[base]
}

// normalizeUserPath canonicalizes user-supplied paths to a safe relative form.
func normalizeUserPath(userPath string) string {
	slash := strings.ReplaceAll(userPath, "\\", "/")
	clean := path.Clean("/" + slash)
	return strings.TrimPrefix(clean, "/")
}

// ResolveInRoot is GuardPath with symlinks resolved: the file the path
// really points at must also be inside root and outside internal
// directories. Use it before opening a user-supplied path directly.
func ResolveInRoot(root, userPath string) (string, error) {
	return resolveInRoot(root, userPath, true)
}

// resolveInRoot checks where userPath really lands. With followLeaf false
// only the parent directories are resolved, for operations that act on a
// symlink itself (rename over it, remove it) rather than on its target.
// A path that does not exist yet is checked through its nearest existing
// ancestor; a dangling symlink on the way is refused, since creating
// through it would write wherever it points.
func resolveInRoot(root, userPath string, followLeaf bool) (string, error) {
	abs, err := GuardPath(root, userPath)
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("eval symlinks: %w", err)
	}
	check := func(real string) error {
		rel, err := filepath.Rel(realRoot, real)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("%w: path outside root (symlink): %s", ErrPathDenied, userPath)
		}
		if hasHiddenComponent(rel) && !userEditableKiwiFiles[filepath.ToSlash(rel)] {
			return fmt.Errorf("%w: symlink into internal path denied: %s", ErrPathDenied, userPath)
		}
		return nil
	}
	dangling := func(p string) bool {
		_, err := os.Lstat(p)
		return err == nil
	}

	if followLeaf {
		real, err := filepath.EvalSymlinks(abs)
		if err == nil {
			return abs, check(real)
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("eval symlinks: %w", err)
		}
		if dangling(abs) {
			return "", fmt.Errorf("%w: dangling symlink: %s", ErrPathDenied, userPath)
		}
	}
	dir, suffix := filepath.Dir(abs), filepath.Base(abs)
	for {
		real, err := filepath.EvalSymlinks(dir)
		if err == nil {
			return abs, check(filepath.Join(real, suffix))
		}
		if !os.IsNotExist(err) {
			return "", fmt.Errorf("eval symlinks: %w", err)
		}
		if dangling(dir) {
			return "", fmt.Errorf("%w: dangling symlink: %s", ErrPathDenied, userPath)
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return abs, nil
		}
		suffix = filepath.Join(filepath.Base(dir), suffix)
		dir = parent
	}
}

func (l *Local) guardPath(path string) (string, error) {
	return resolveInRoot(l.root, path, true)
}

// guardLink resolves only the parent directories, for writes (which rename
// over the final path) and deletes (which remove a symlink, not its target).
func (l *Local) guardLink(path string) (string, error) {
	return resolveInRoot(l.root, path, false)
}

func (l *Local) Read(_ context.Context, path string) ([]byte, error) {
	abs, err := l.guardPath(path)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(abs)
}

func (l *Local) ReadFrontmatter(_ context.Context, path string) (map[string]any, error) {
	abs, err := l.guardPath(path)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var buf bytes.Buffer
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024), markdown.MaxFrontmatterBytes+1024)
	lineNo := 0
	for scanner.Scan() {
		line := scanner.Bytes()
		lineNo++
		if lineNo == 1 && !bytes.Equal(bytes.TrimRight(line, "\r"), []byte("---")) {
			return map[string]any{}, nil
		}
		if buf.Len()+len(line)+1 > markdown.MaxFrontmatterBytes+8 {
			return map[string]any{}, nil
		}
		buf.Write(line)
		buf.WriteByte('\n')
		if lineNo > 1 && bytes.Equal(bytes.TrimRight(line, "\r"), []byte("---")) {
			return markdown.Frontmatter(buf.Bytes())
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return map[string]any{}, nil
}

func (l *Local) ReadFrontmatterError(_ context.Context, path string) (string, error) {
	abs, err := l.guardPath(path)
	if err != nil {
		return "", err
	}
	content, err := os.ReadFile(abs)
	if err != nil {
		return "", err
	}
	for _, issue := range markdown.LintMarkdown(content) {
		if issue.Rule == "frontmatter-yaml-invalid" {
			return fmt.Sprintf("%s (line %d): %s", issue.Rule, issue.Line, issue.Message), nil
		}
	}
	return "", nil
}

func (l *Local) Write(_ context.Context, path string, content []byte) error {
	abs, err := l.guardPath(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("create parent dirs: %w", err)
	}

	tmp, err := os.CreateTemp(dir, ".kiwi-write-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()
	defer func() {
		// Clean up the temp file on any failure path.
		if tmpName != "" {
			os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp file: %w", err)
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}
	if err := os.Rename(tmpName, abs); err != nil {
		return fmt.Errorf("rename temp to target: %w", err)
	}
	tmpName = "" // rename succeeded — don't remove in defer

	// fsync the parent directory so the new directory entry is durable.
	d, err := os.Open(dir)
	if err != nil {
		return nil // file is already in place; dir sync failure is non-fatal
	}
	d.Sync()
	d.Close()
	return nil
}

func (l *Local) Delete(_ context.Context, path string) error {
	abs, err := l.guardLink(path)
	if err != nil {
		return err
	}
	return os.Remove(abs)
}

func (l *Local) List(_ context.Context, path string) ([]Entry, error) {
	abs, err := l.guardPath(path)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(abs)
	if err != nil {
		return nil, err
	}

	// Normalize the dir path: strip leading/trailing slashes for consistent joining.
	cleanDir := strings.Trim(path, "/")

	result := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if hidden(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		var relPath string
		if cleanDir == "" {
			relPath = e.Name()
		} else {
			relPath = cleanDir + "/" + e.Name()
		}
		if e.IsDir() {
			relPath += "/"
		}
		result = append(result, Entry{
			Path:    relPath,
			Name:    e.Name(),
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
		})
	}
	return result, nil
}

func (l *Local) Stat(_ context.Context, path string) (*Entry, error) {
	abs, err := l.guardPath(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	return &Entry{
		Path:    path,
		Name:    info.Name(),
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		ModTime: info.ModTime(),
	}, nil
}

func (l *Local) Exists(_ context.Context, path string) bool {
	abs, err := l.guardPath(path)
	if err != nil {
		return false
	}
	_, err = os.Stat(abs)
	return err == nil
}
