package api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kiwifs/kiwifs/internal/analytics"
	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/pipeline"
	"github.com/kiwifs/kiwifs/internal/preferences"
	"github.com/kiwifs/kiwifs/internal/search"
	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/kiwifs/kiwifs/internal/tracing"
	"github.com/labstack/echo/v4"
)

func init() {
	for ext, ct := range map[string]string{
		".avif": "image/avif",
		".heic": "image/heic",
		".heif": "image/heif",
		".flac": "audio/flac",
		".m4a":  "audio/mp4",
		".opus": "audio/ogg",
		".webm": "video/webm",
		".mov":  "video/quicktime",
	} {
		mime.AddExtensionType(ext, ct)
	}
}

// Tree godoc
//
//	@Summary		Get directory tree
//	@Description	Returns the hierarchical directory tree starting from a specific path.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			path	query		string	false	"Directory path to start tree building from (defaults to '/')"
//	@Success		200		{object}	treeEntry
//	@Failure		400		{object}	map[string]string
//	@Failure		404		{object}	map[string]string
//	@Failure		500		{object}	map[string]string
//	@Router			/api/kiwi/tree [get]
func (h *Handlers) Tree(c echo.Context) error {
	path := c.QueryParam("path")
	if path == "" {
		path = "/"
	}
	ent, err := h.cachedTree(c.Request().Context(), path)
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if os.IsNotExist(err) {
			return echo.NewHTTPError(http.StatusNotFound, "path not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	c.Response().Header().Set("ETag", ent.etag)
	c.Response().Header().Set("Cache-Control", "private, no-cache")
	if etagMatches(c.Request().Header.Get("If-None-Match"), ent.etag) {
		return c.NoContent(http.StatusNotModified)
	}
	return c.JSONBlob(http.StatusOK, ent.body)
}

// treeCacheTTL bounds how stale a cached tree can get from edits the
// pipeline never sees (files changed on disk with the watcher off). Writes
// through the pipeline, including watcher-observed ones, invalidate at once.
var treeCacheTTL = 30 * time.Second

const maxTreeCacheEntries = 256

type treeCacheEntry struct {
	gen  uint64
	at   time.Time
	body []byte
	etag string
}

func (h *Handlers) invalidateTreeCache() {
	h.treeMu.Lock()
	h.treeGen++
	h.treeCache = nil
	h.treeMu.Unlock()
}

func (h *Handlers) lookupTree(key string) (treeCacheEntry, uint64, bool) {
	h.treeMu.Lock()
	defer h.treeMu.Unlock()
	ent, ok := h.treeCache[key]
	if ok && ent.gen == h.treeGen && time.Since(ent.at) < treeCacheTTL {
		return ent, h.treeGen, true
	}
	return treeCacheEntry{}, h.treeGen, false
}

func (h *Handlers) cachedTree(ctx context.Context, path string) (treeCacheEntry, error) {
	key := strings.Trim(path, "/")
	if ent, _, ok := h.lookupTree(key); ok {
		return ent, nil
	}
	v, err, _ := h.treeGroup.Do(key, func() (any, error) {
		ent, gen, ok := h.lookupTree(key)
		if ok {
			return ent, nil
		}
		st, err := storage.BuildTree(context.WithoutCancel(ctx), h.store, path, maxTreeDepth)
		if err != nil {
			return nil, err
		}
		tree := toTreeEntry(st)
		h.addPermalinks(tree)
		body, err := json.Marshal(tree)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(body)
		ent = treeCacheEntry{gen: gen, at: time.Now(), body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
		h.treeMu.Lock()
		// A write that landed mid-walk bumped the generation; this result
		// may predate it, so serve it once but don't keep it.
		if gen == h.treeGen {
			if h.treeCache == nil {
				h.treeCache = make(map[string]treeCacheEntry)
			}
			if len(h.treeCache) < maxTreeCacheEntries {
				h.treeCache[key] = ent
			}
		}
		h.treeMu.Unlock()
		return ent, nil
	})
	if err != nil {
		return treeCacheEntry{}, err
	}
	return v.(treeCacheEntry), nil
}

// etagMatches reports whether an If-None-Match header (which may list
// several, possibly weak, tags) matches etag.
func etagMatches(header, etag string) bool {
	want := strings.Trim(etag, `"`)
	for _, tag := range strings.Split(header, ",") {
		tag = strings.TrimSpace(tag)
		if tag == "*" || strings.Trim(strings.TrimPrefix(tag, "W/"), `"`) == want {
			return true
		}
	}
	return false
}

func toTreeEntry(st *storage.TreeEntry) *treeEntry {
	if st == nil {
		return nil
	}
	e := &treeEntry{
		Path:  st.Path,
		Name:  st.Name,
		IsDir: st.IsDir,
		Size:  st.Size,
	}
	for _, c := range st.Children {
		e.Children = append(e.Children, toTreeEntry(c))
	}
	return e
}

func (h *Handlers) addPermalinks(entry *treeEntry) {
	if entry == nil {
		return
	}
	if !entry.IsDir && entry.Path != "" {
		entry.Permalink = config.Permalink(h.publicURL, entry.Path)
	}
	for _, child := range entry.Children {
		h.addPermalinks(child)
	}
}

// ReadFile godoc
//
//	@Summary		Read file content or metadata
//	@Description	Reads a file's content or metadata from the file system. Supports conditional GET using ETag/Last-Modified, link resolution, and metadata-only output.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			path				query		string	true	"Path of the file to read (must start with '/')"
//	@Param			metadata_only		query		bool	false	"If true, returns only the Markdown frontmatter metadata as JSON"
//	@Param			resolve_links		query		bool	false	"If true, resolves wiki-style links in markdown files"
//	@Param			source				query		string	false	"Referrer or source recording page views"
//	@Param			If-None-Match		header		string	false	"ETag to check for caching (returns 304 Not Modified if matched)"
//	@Param			If-Modified-Since	header		string	false	"HTTP date to check for caching"
//	@Success		200					{string}	string	"File content (raw bytes) or JSON metadata"
//	@Success		304					{string}	string	"Not Modified"
//	@Failure		400					{object}	map[string]string
//	@Failure		404					{object}	map[string]string
//	@Failure		500					{object}	map[string]string
//	@Router			/api/kiwi/file [get]
func (h *Handlers) ReadFile(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}

	if scope, ok := c.Get(keyPathScopeCtxKey).(func(string) bool); ok && !h.scopedRead(scope)(path) {
		return echo.NewHTTPError(http.StatusNotFound, "file not found")
	}
	if h.viewReg != nil && h.viewReg.IsStale(path) {
		_, _ = h.viewReg.RegenerateIfStale(c.Request().Context(), path)
	}

	content, err := readFileOr404(c.Request().Context(), h.store, path)
	if err != nil {
		return err
	}

	abs := h.store.AbsPath(path)
	if linfo, lerr := os.Lstat(abs); lerr == nil && linfo.Mode()&os.ModeSymlink != 0 {
		c.Response().Header().Set("X-File-Type", "symlink")
	}

	resolve := c.QueryParam("resolve_links") == "true" && h.publicURL != "" && h.linkResolver != nil && c.QueryParam("metadata_only") != "true"
	rawETag := pipeline.ETag(content)
	etag := fmt.Sprintf(`"%s"`, rawETag)
	c.Response().Header().Set("ETag", etag)
	tracing.Record(c.Request().Context(), tracing.Event{Kind: tracing.KindRead, Path: path, ETag: rawETag})
	setFileCacheHeaders(c, path)

	var modTime time.Time
	if info, serr := h.store.Stat(c.Request().Context(), path); serr == nil {
		modTime = info.ModTime.UTC()
		c.Response().Header().Set("Last-Modified", modTime.Format(http.TimeFormat))
	}

	// The raw file ETag cannot validate a reader-specific representation:
	// ACLs and linked pages can change without a write to this page.
	if resolve {
		c.Response().Header().Set("Cache-Control", "private, no-store")
	} else {
		if match := c.Request().Header.Get("If-None-Match"); match != "" {
			if match == "*" || match == etag || strings.Trim(match, `"`) == strings.Trim(etag, `"`) {
				return c.NoContent(http.StatusNotModified)
			}
		}
		if !modTime.IsZero() {
			if ims := c.Request().Header.Get("If-Modified-Since"); ims != "" {
				if t, perr := http.ParseTime(ims); perr == nil {
					if !modTime.Truncate(time.Second).After(t) {
						return c.NoContent(http.StatusNotModified)
					}
				}
			}
		}
	}
	if pl := config.Permalink(h.publicURL, path); pl != "" {
		c.Response().Header().Set("X-Permalink", pl)
	}

	if storage.IsKnowledgeFile(path) && !analytics.IsBot(c.Request().UserAgent()) {
		if recorder, ok := h.searcher.(search.PageViewRecorder); ok {
			_ = recorder.RecordPageView(c.Request().Context(), path, pageViewSource(c))
		}
	}

	if c.QueryParam("metadata_only") == "true" {
		fm := extractFrontmatter(content)
		return c.JSON(http.StatusOK, fm)
	}

	if resolve {
		content = []byte(h.requestLinks(c).Resolve(c.Request().Context(), string(content)))
		tracing.Record(c.Request().Context(), tracing.Event{Kind: tracing.KindLinkResolve, Path: path, Detail: "wiki-links resolved"})
	}

	return serveWorkspaceBlob(c, path, content)
}

// setFileCacheHeaders keeps markdown reads fresh while allowing immutable-ish assets
// to use browser caching. The guard-clause form avoids coupling the two policies.
func setFileCacheHeaders(c echo.Context, path string) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".md" || ext == ".markdown" {
		c.Response().Header().Set("Cache-Control", "no-cache")
		return
	}
	c.Response().Header().Set("Cache-Control", "public, max-age=3600, must-revalidate")
	c.Response().Header().Set("Vary", "Authorization, Cookie")
}

func pageViewSource(c echo.Context) string {
	source := c.QueryParam("source")
	if source == "" {
		source = c.Request().Header.Get("X-Kiwi-Source")
	}
	if source == "" {
		source = "api"
	}
	return source
}

type patchFrontmatterRequest struct {
	Fields map[string]any `json:"fields"`
}

// PatchFile godoc
//
//	@Summary		Partially update a file
//	@Description	Applies a partial update to a file. With merge=frontmatter, merges YAML frontmatter fields into an existing markdown file while preserving the body byte-for-byte.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			path		query		string	true	"Path of the file to patch (must start with '/')"
//	@Param			merge		query		string	true	"Merge mode; only frontmatter is supported"
//	@Param			body		body		object	true	"Frontmatter fields to merge (e.g. {\"last_executed\":\"2026-06-15\",\"execution_count\":5})"
//	@Param			If-Match	header		string	false	"ETag to check for conflict (prevents update if the file changed)"
//	@Param			X-Actor		header		string	false	"Actor identity performing the write"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	map[string]string
//	@Failure		404			{object}	map[string]string
//	@Failure		409			{object}	map[string]string
//	@Failure		422			{object}	map[string]string
//	@Failure		500			{object}	map[string]string
//	@Router			/api/kiwi/file [patch]
func (h *Handlers) PatchFile(c echo.Context) error {
	if c.QueryParam("merge") != "frontmatter" {
		return echo.NewHTTPError(http.StatusBadRequest, "unsupported merge mode; only merge=frontmatter is supported")
	}
	path, err := requirePath(c)
	if err != nil {
		return err
	}
	var fields map[string]any
	if err := bindJSON(c, &fields); err != nil {
		return err
	}
	return h.patchFrontmatterFields(c, path, fields)
}

func (h *Handlers) PatchFrontmatter(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}
	var req patchFrontmatterRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	return h.patchFrontmatterFields(c, path, req.Fields)
}

func (h *Handlers) patchFrontmatterFields(c echo.Context, path string, fields map[string]any) error {
	if !storage.IsKnowledgeFile(path) {
		return echo.NewHTTPError(http.StatusBadRequest, "frontmatter patch requires a markdown file")
	}
	if len(fields) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "at least one frontmatter field is required")
	}
	if _, err := readFileOr404(c.Request().Context(), h.store, path); err != nil {
		return err
	}
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))
	ifMatch := strings.Trim(c.Request().Header.Get("If-Match"), `"`)
	manager := pipeline.NormalizeActor(c.Request().Header.Get("X-Field-Manager"))
	force := c.QueryParam("force") == "true"
	res, err := h.pipe.PatchFrontmatterAs(c.Request().Context(), path, fields, ifMatch, actor, manager, force)
	if err != nil {
		var fc *pipeline.FieldConflictError
		if errors.As(err, &fc) {
			return c.JSON(http.StatusConflict, map[string]any{"error": err.Error(), "conflicts": fc.Conflicts})
		}
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, pipeline.ErrConflict) {
			return echo.NewHTTPError(http.StatusConflict, "file modified since last read — re-fetch and retry")
		}
		if errors.Is(err, pipeline.ErrTransitionDenied) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrWriteRejected) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrAppendOnly) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrValidationFailed) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	c.Response().Header().Set("ETag", fmt.Sprintf(`"%s"`, res.ETag))
	tracing.Record(c.Request().Context(), tracing.Event{Kind: tracing.KindWrite, Path: path, ETag: res.ETag, Detail: "frontmatter patch"})
	return c.JSON(http.StatusOK, map[string]string{"path": res.Path, "etag": res.ETag})
}

// Readlink godoc
//
//	@Summary		Read symlink target
//	@Description	Returns the target path of a symbolic link.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			path	query		string	true	"Path of the symlink (must start with '/')"
//	@Success		200		{string}	string	"Target path of the symlink"
//	@Failure		400		{object}	map[string]string
//	@Failure		404		{object}	map[string]string
//	@Router			/api/kiwi/readlink [get]
func (h *Handlers) Readlink(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}
	root := h.store.AbsPath("")
	abs, err := storage.GuardPath(root, path)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	target, err := os.Readlink(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return echo.NewHTTPError(http.StatusNotFound, "not found")
		}
		return echo.NewHTTPError(http.StatusBadRequest, "not a symlink")
	}
	return c.String(http.StatusOK, target)
}

type resolveLinksRequest struct {
	Content string `json:"content"`
}

// ResolveLinks godoc
//
//	@Summary		Resolve wiki links in content
//	@Description	Resolves wiki-style links in the provided content body and returns the updated content.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			body	body		resolveLinksRequest	true	"Content to resolve links in"
//	@Success		200		{object}	map[string]string
//	@Failure		400		{object}	map[string]string
//	@Router			/api/kiwi/resolve-links [post]
func (h *Handlers) ResolveLinks(c echo.Context) error {
	var req resolveLinksRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if h.publicURL == "" {
		return c.JSON(http.StatusOK, map[string]string{"content": req.Content})
	}
	resolved := req.Content
	if h.linkResolver != nil {
		resolved = h.requestLinks(c).Resolve(c.Request().Context(), req.Content)
	}
	return c.JSON(http.StatusOK, map[string]string{"content": resolved})
}

// WriteFile godoc
//
//	@Summary		Write file or create symlink
//	@Description	Writes content to a file. If the Content-Type header is application/x-symlink, creates a symbolic link instead. Supports optimistic concurrency control.
//	@Tags			files
//	@Security		BearerAuth
//	@Accept			plain,octet-stream,application/x-symlink
//	@Param			path			query		string	true	"Path of the file to write (must start with '/')"
//	@Param			body			body		string	true	"File content or symlink target path (max 32MB)"
//	@Param			If-Match		header		string	false	"ETag to check for conflict (prevents update if the file changed)"
//	@Param			X-Actor			header		string	false	"Actor identity performing the write"
//	@Param			X-Provenance	header		string	false	"Provenance metadata header"
//	@Success		200				{object}	map[string]string
//	@Failure		400				{object}	map[string]string
//	@Failure		409				{object}	map[string]string
//	@Failure		413				{object}	map[string]string
//	@Failure		422				{object}	map[string]string
//	@Failure		500				{object}	map[string]string
//	@Router			/api/kiwi/file [put]
func (h *Handlers) WriteFile(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}

	ifMatch := strings.Trim(c.Request().Header.Get("If-Match"), `"`)

	const maxFileBody = 32 << 20
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxFileBody+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read body")
	}
	if len(body) > maxFileBody {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "file exceeds 32 MB limit")
	}

	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))

	if c.Request().Header.Get("Content-Type") == "application/x-symlink" {
		if err := h.pipe.CreateSymlink(c.Request().Context(), path, string(body), actor); err != nil {
			if errors.Is(err, storage.ErrPathDenied) {
				return echo.NewHTTPError(http.StatusBadRequest, err.Error())
			}
			return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
		}
		return c.JSON(http.StatusOK, map[string]string{"path": path, "type": "symlink"})
	}

	if provType, provID, ok := pipeline.ParseProvenanceHeader(c.Request().Header.Get("X-Provenance")); ok {
		injected, perr := pipeline.InjectProvenance(body, provType, provID, actor)
		if perr != nil {
			return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("provenance: %v", perr))
		}
		body = injected
	}

	res, err := h.pipe.WriteWithOpts(c.Request().Context(), path, body, actor, pipeline.WriteOpts{IfMatch: ifMatch})
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, pipeline.ErrConflict) {
			return echo.NewHTTPError(http.StatusConflict, "file modified since last read — re-fetch and retry")
		}
		if errors.Is(err, pipeline.ErrTransitionDenied) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrWriteRejected) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrAppendOnly) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrValidationFailed) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	c.Response().Header().Set("ETag", fmt.Sprintf(`"%s"`, res.ETag))
	tracing.Record(c.Request().Context(), tracing.Event{Kind: tracing.KindWrite, Path: path, ETag: res.ETag})
	return c.JSON(http.StatusOK, map[string]string{
		"path": res.Path,
		"etag": res.ETag,
	})
}

type bulkFile struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	// IfMatch, when set, is the ETag this file must still have; otherwise
	// the whole batch fails with 409 and nothing is written.
	IfMatch string `json:"if_match,omitempty"`
}

type bulkRequest struct {
	Files   []bulkFile `json:"files"`
	Actor   string     `json:"actor,omitempty"`
	Message string     `json:"message,omitempty"`
}

type bulkResult struct {
	Path string `json:"path"`
	ETag string `json:"etag"`
}

type bulkResponse struct {
	Count int          `json:"count"`
	Files []bulkResult `json:"files"`
}

// BulkWrite godoc
//
//	@Summary		Bulk write multiple files
//	@Description	Writes multiple files in a single transaction/operation.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			body			body		bulkRequest	true	"Bulk write request payload containing list of files, actor, and commit message"
//	@Param			X-Provenance	header		string		false	"Provenance metadata header applied to all files if present"
//	@Success		200				{object}	bulkResponse
//	@Failure		400				{object}	map[string]string
//	@Failure		409				{object}	map[string]string
//	@Failure		422				{object}	map[string]string
//	@Failure		500				{object}	map[string]string
//	@Router			/api/kiwi/bulk [post]
func (h *Handlers) BulkWrite(c echo.Context) error {
	var req bulkRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if len(req.Files) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "files is required and must be non-empty")
	}

	actor := sanitizeActor(req.Actor)
	if actor == "anonymous" {
		actor = sanitizeActor(c.Request().Header.Get("X-Actor"))
	}

	provType, provID, hasProv := pipeline.ParseProvenanceHeader(c.Request().Header.Get("X-Provenance"))

	files := make([]struct {
		Path    string
		Content []byte
	}, len(req.Files))
	ifMatch := map[string]string{}
	for i, f := range req.Files {
		files[i].Path = f.Path
		if f.IfMatch != "" {
			ifMatch[f.Path] = strings.Trim(f.IfMatch, `"`)
		}
		content := []byte(f.Content)
		if hasProv {
			injected, perr := pipeline.InjectProvenance(content, provType, provID, actor)
			if perr != nil {
				return echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("provenance on %s: %v", f.Path, perr))
			}
			content = injected
		}
		files[i].Content = content
	}
	pipeResults, err := h.pipe.BulkWriteIfMatch(c.Request().Context(), files, ifMatch, actor, req.Message)
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, pipeline.ErrConflict) {
			return echo.NewHTTPError(http.StatusConflict, err.Error()+" — re-read and retry")
		}
		if errors.Is(err, pipeline.ErrTransitionDenied) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrWriteRejected) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrAppendOnly) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrValidationFailed) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	results := make([]bulkResult, len(pipeResults))
	for i, r := range pipeResults {
		results[i] = bulkResult{Path: r.Path, ETag: r.ETag}
	}
	return c.JSON(http.StatusOK, bulkResponse{Count: len(results), Files: results})
}

const defaultMaxAssetSize = 100 << 20 // 100 MiB

var defaultAllowedAssetTypes = []string{
	// Images
	"image/png",
	"image/jpeg",
	"image/gif",
	"image/webp",
	"image/svg+xml",
	"image/avif",
	"image/heic",
	"image/heif",
	"image/bmp",

	// Video
	"video/mp4",
	"video/webm",
	"video/ogg",
	"video/quicktime",

	// Audio
	"audio/mpeg",
	"audio/ogg",
	"audio/wav",
	"audio/webm",
	"audio/flac",
	"audio/aac",
	"audio/mp4",

	// Documents
	"application/pdf",
}

type uploadResponse struct {
	Path        string `json:"path"`
	Markdown    string `json:"markdown"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
	ETag        string `json:"etag"`
}

// UploadAsset godoc
//
//	@Summary		Upload an asset file
//	@Description	Uploads an image, video, audio, or PDF asset file to the specified directory.
//	@Tags			files
//	@Security		BearerAuth
//	@Accept			mpfd
//	@Param			path	query		string	false	"Subdirectory path to upload the asset into (e.g. 'images')"
//	@Param			file	formData	file	true	"The asset file to upload"
//	@Param			X-Actor	header		string	false	"Actor identity performing the upload"
//	@Success		200		{object}	uploadResponse
//	@Failure		400		{object}	map[string]string
//	@Failure		413		{object}	map[string]string
//	@Failure		415		{object}	map[string]string
//	@Failure		500		{object}	map[string]string
//	@Router			/api/kiwi/assets [post]
func (h *Handlers) UploadAsset(c echo.Context) error {
	dir := strings.TrimSpace(c.QueryParam("path"))
	dir = strings.Trim(dir, "/")
	if strings.Contains(dir, "..") {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid path")
	}

	file, err := c.FormFile("file")
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "file field is required")
	}

	maxSize := h.assetMaxSize()
	if file.Size > maxSize {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge,
			fmt.Sprintf("file exceeds %d-byte limit", maxSize))
	}

	name := filepath.Base(file.Filename)
	if name == "." || name == "/" || name == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid filename")
	}
	if strings.HasPrefix(name, ".") {
		return echo.NewHTTPError(http.StatusBadRequest, "hidden filenames are not allowed")
	}

	src, err := file.Open()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to open upload")
	}
	defer src.Close()
	content, err := io.ReadAll(io.LimitReader(src, maxSize+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read upload")
	}
	if int64(len(content)) > maxSize {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge,
			fmt.Sprintf("file exceeds %d-byte limit", maxSize))
	}

	ct := detectContentType(name, content)
	ct = strings.SplitN(ct, ";", 2)[0]
	ct = strings.TrimSpace(ct)
	if !h.assetAllowed(ct) {
		return echo.NewHTTPError(http.StatusUnsupportedMediaType,
			fmt.Sprintf("content type %q is not in the allowlist", ct))
	}

	fullPath := name
	if dir != "" {
		fullPath = dir + "/" + name
	}
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))
	res, err := h.pipe.Write(c.Request().Context(), fullPath, content, actor)
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	return c.JSON(http.StatusOK, uploadResponse{
		Path:        res.Path,
		Markdown:    assetMarkdown(res.Path, name, ct),
		ContentType: ct,
		Size:        int64(len(content)),
		ETag:        res.ETag,
	})
}

func (h *Handlers) assetMaxSize() int64 {
	if h.assets.MaxFileSize == "" {
		return defaultMaxAssetSize
	}
	n, err := parseSize(h.assets.MaxFileSize)
	if err != nil || n <= 0 {
		return defaultMaxAssetSize
	}
	return n
}

func (h *Handlers) assetAllowed(ct string) bool {
	allowed := h.assets.AllowedTypes
	if len(allowed) == 0 {
		allowed = defaultAllowedAssetTypes
	}
	ct = strings.ToLower(ct)
	for _, a := range allowed {
		if strings.EqualFold(a, ct) {
			return true
		}
	}
	return false
}

func assetMarkdown(path, name, ct string) string {
	alt := strings.TrimSuffix(name, filepath.Ext(name))
	if alt == "" {
		alt = name
	}
	url := "/raw/" + path
	switch {
	case strings.HasPrefix(ct, "image/"),
		strings.HasPrefix(ct, "video/"),
		strings.HasPrefix(ct, "audio/"):
		return fmt.Sprintf("![%s](%s)", alt, url)
	default:
		return fmt.Sprintf("[%s](%s)", alt, url)
	}
}

// ServeRawFile godoc
//
//	@Summary		Serve raw file content
//	@Description	Serves a raw file from the filesystem. When auth is enabled, requires an Authorization header, a signature from /api/kiwi/raw-sign (exp and sig query params), or a file that is already public (published page assets, branding).
//	@Tags			files
//	@Param			filepath	path		string	true	"Path to the raw file"
//	@Param			exp			query		string	false	"Signature expiry (from /api/kiwi/raw-sign)"
//	@Param			sig			query		string	false	"Signature (from /api/kiwi/raw-sign)"
//	@Success		200			{string}	string	"Raw file bytes"
//	@Failure		400			{object}	map[string]string
//	@Failure		401			{object}	map[string]string
//	@Failure		403			{object}	map[string]string
//	@Failure		404			{object}	map[string]string
//	@Failure		500			{object}	map[string]string
//	@Router			/raw/{filepath} [get]
func (h *Handlers) ServeRawFile(c echo.Context) error {
	path := rawParamPath(c)
	abs, err := storage.ResolveInRoot(h.store.AbsPath(""), path)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	content, err := os.ReadFile(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return echo.NewHTTPError(http.StatusNotFound, "not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	cacheScope := "public"
	if private, _ := c.Get(rawPrivateCtxKey).(bool); private {
		cacheScope = "private"
	}
	c.Response().Header().Set("Cache-Control", cacheScope+", max-age=3600, must-revalidate")
	return serveWorkspaceBlob(c, path, content)
}

func parseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	i := 0
	for i < len(s) && (s[i] == '.' || (s[i] >= '0' && s[i] <= '9')) {
		i++
	}
	numStr := s[:i]
	unit := strings.ToLower(strings.TrimSpace(s[i:]))
	if numStr == "" {
		return 0, fmt.Errorf("missing number in %q", s)
	}
	n, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number %q", numStr)
	}
	var mul float64
	switch unit {
	case "", "b":
		mul = 1
	case "k", "kb":
		mul = 1000
	case "kib":
		mul = 1024
	case "m", "mb":
		mul = 1000 * 1000
	case "mib":
		mul = 1024 * 1024
	case "g", "gb":
		mul = 1000 * 1000 * 1000
	case "gib":
		mul = 1024 * 1024 * 1024
	default:
		return 0, fmt.Errorf("unknown unit %q", unit)
	}
	return int64(n * mul), nil
}

type renameRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RenameFile godoc
//
//	@Summary		Rename a file
//	@Description	Renames a file through the refactor engine: wiki and markdown links to it are respelled and verified, and the move and every relinked page land in one commit. Fails with 409 if the destination exists or a link could not be kept.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			update_links	query		bool			false	"If true, automatically updates links to the renamed file (default true)"
//	@Param			overwrite		query		bool			false	"Replace an existing destination, like rename(2) (for protocol clients' atomic saves)"
//	@Param			body			body		renameRequest	true	"Rename request body containing source and target paths"
//	@Param			X-Actor			header		string			false	"Actor identity performing the rename"
//	@Success		200				{object}	map[string]interface{}
//	@Failure		400				{object}	map[string]string
//	@Failure		404				{object}	map[string]string
//	@Failure		500				{object}	map[string]string
//	@Router			/api/kiwi/rename [post]
func (h *Handlers) RenameFile(c echo.Context) error {
	var req renameRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if req.From == "" || req.To == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "from and to are required")
	}

	updateLinks := c.QueryParam("update_links") != "false"
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))

	var res pipeline.Result
	var updatedLinks []string
	var err error
	if c.QueryParam("overwrite") == "true" {
		res, updatedLinks, err = h.pipe.RenameReplacing(c.Request().Context(), req.From, req.To, actor)
	} else {
		res, updatedLinks, err = h.pipe.RenameWithLinks(c.Request().Context(), req.From, req.To, actor, updateLinks)
	}
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, os.ErrNotExist) {
			return echo.NewHTTPError(http.StatusNotFound, "source file not found")
		}
		if errors.Is(err, pipeline.ErrPlanInvalid) || errors.Is(err, pipeline.ErrPlanStale) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	resp := map[string]any{
		"from": req.From,
		"to":   res.Path,
		"etag": res.ETag,
	}
	if len(updatedLinks) > 0 {
		resp["updated_links"] = updatedLinks
	}
	return c.JSON(http.StatusOK, resp)
}

// RenameDir godoc
//
//	@Summary		Rename a directory
//	@Description	Moves a directory through the refactor engine, relinking references from outside and relative links inside, in one commit. Fails with 409 if any destination exists.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			body	body		renameRequest	true	"Rename request body containing source and target directory paths"
//	@Param			X-Actor	header		string			false	"Actor identity performing the rename"
//	@Success		200		{object}	map[string]interface{}
//	@Failure		400		{object}	map[string]string
//	@Failure		404		{object}	map[string]string
//	@Failure		500		{object}	map[string]string
//	@Router			/api/kiwi/rename-dir [post]
func (h *Handlers) RenameDir(c echo.Context) error {
	var req renameRequest
	if err := bindJSON(c, &req); err != nil {
		return err
	}
	if req.From == "" || req.To == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "from and to are required")
	}

	updateLinks := c.QueryParam("update_links") != "false"
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))

	res, err := h.pipe.RenameDirWithLinks(c.Request().Context(), req.From, req.To, actor, updateLinks)
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, os.ErrNotExist) {
			return echo.NewHTTPError(http.StatusNotFound, "source directory not found")
		}
		if errors.Is(err, pipeline.ErrPlanInvalid) || errors.Is(err, pipeline.ErrPlanStale) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}

	resp := map[string]any{
		"from":    req.From,
		"to":      req.To,
		"renamed": res.Renamed,
	}
	if len(res.UpdatedLinks) > 0 {
		resp["updated_links"] = res.UpdatedLinks
	}
	return c.JSON(http.StatusOK, resp)
}

// AppendFile godoc
//
//	@Summary		Append content to a file
//	@Description	Appends text/binary content to an existing file, separated by a separator.
//	@Tags			files
//	@Security		BearerAuth
//	@Accept			plain,octet-stream
//	@Param			path		query		string	true	"Path of the file to append to (must start with '/')"
//	@Param			separator	query		string	false	"Separator to insert before the appended content (default newline)"
//	@Param			body		body		string	true	"Content to append (max 32MB)"
//	@Param			X-Actor		header		string	false	"Actor identity performing the append"
//	@Success		200			{object}	map[string]string
//	@Failure		400			{object}	map[string]string
//	@Failure		409			{object}	map[string]string
//	@Failure		413			{object}	map[string]string
//	@Failure		422			{object}	map[string]string
//	@Failure		500			{object}	map[string]string
//	@Router			/api/kiwi/file/append [post]
func (h *Handlers) AppendFile(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}
	const maxAppendBody = 32 << 20
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxAppendBody+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read body")
	}
	if len(body) > maxAppendBody {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "body exceeds 32 MB limit")
	}
	separator := c.QueryParam("separator")
	if separator == "" {
		separator = "\n"
	}
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))
	res, err := h.pipe.Append(c.Request().Context(), path, string(body), separator, actor)
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, pipeline.ErrTransitionDenied) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrWriteRejected) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrAppendOnly) {
			return echo.NewHTTPError(http.StatusConflict, err.Error())
		}
		if errors.Is(err, pipeline.ErrValidationFailed) {
			return echo.NewHTTPError(http.StatusUnprocessableEntity, err.Error())
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	c.Response().Header().Set("ETag", fmt.Sprintf(`"%s"`, res.ETag))
	tracing.Record(c.Request().Context(), tracing.Event{Kind: tracing.KindWrite, Path: path, ETag: res.ETag})
	return c.JSON(http.StatusOK, map[string]string{
		"path": res.Path,
		"etag": res.ETag,
	})
}

// DeleteFile godoc
//
//	@Summary		Delete a file
//	@Description	Moves a file to the trash (.kiwi/trash/) so it can be restored with POST /api/kiwi/trash/restore. Pass permanent=true, or disable [trash] in config.toml, to delete it outright.
//	@Tags			files
//	@Security		BearerAuth
//	@Param			path		query		string	true	"Path of the file to delete (must start with '/')"
//	@Param			permanent	query		bool	false	"Skip the trash and delete the file outright"
//	@Param			X-Actor		header		string	false	"Actor identity performing the delete"
//	@Success		200			{object}	deleteFileResponse
//	@Failure		400			{object}	map[string]string
//	@Failure		404			{object}	map[string]string
//	@Failure		500			{object}	map[string]string
//	@Router			/api/kiwi/file [delete]
func (h *Handlers) DeleteFile(c echo.Context) error {
	path, err := requirePath(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if !h.store.Exists(ctx, path) {
		return echo.NewHTTPError(http.StatusNotFound, "file not found")
	}
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))

	item, err := h.pipe.DeleteOrTrash(ctx, path, actor, c.QueryParam("permanent") == "true")
	if err != nil {
		if errors.Is(err, storage.ErrPathDenied) {
			return echo.NewHTTPError(http.StatusBadRequest, err.Error())
		}
		if errors.Is(err, os.ErrNotExist) {
			return echo.NewHTTPError(http.StatusNotFound, "file not found")
		}
		return echo.NewHTTPError(http.StatusInternalServerError, err.Error())
	}
	tracing.Record(ctx, tracing.Event{Kind: tracing.KindDelete, Path: path})
	resp := deleteFileResponse{Deleted: path}
	if item != nil {
		resp.Trashed = true
		resp.RestoreID = item.ID
	}
	return c.JSON(http.StatusOK, resp)
}

type deleteFileResponse struct {
	Deleted   string `json:"deleted"`
	Trashed   bool   `json:"trashed,omitempty"`
	RestoreID string `json:"restore_id,omitempty"`
}

// meDir resolves the personal state directory for the current user.
// If auth is configured and the request has a real actor identity,
// state is stored under .kiwi/users/{actor}/state/ (portable, per-user).
// Otherwise (no auth, single-user mode), it falls back to .me/ (device-only).
func (h *Handlers) meDir(c echo.Context) string {
	actor := sanitizeActor(c.Request().Header.Get("X-Actor"))
	if preferences.IsPersistableUser(actor) {
		userID := preferences.UserID(actor)
		if userID != "" {
			return filepath.Join(h.root, ".kiwi", "users", userID, "state")
		}
	}
	return filepath.Join(h.root, ".me")
}

// ReadMyNote serves the companion personal note for a given page path.
// Resolves storage via meDir (auth-aware).
func (h *Handlers) ReadMyNote(c echo.Context) error {
	pagePath := c.QueryParam("path")
	if pagePath == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "path is required")
	}

	base := filepath.Base(pagePath)
	notePath := filepath.Join(h.meDir(c), base)

	data, err := os.ReadFile(notePath)
	if err != nil {
		if os.IsNotExist(err) {
			return c.NoContent(http.StatusNotFound)
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to read note")
	}

	return c.Blob(http.StatusOK, "text/markdown; charset=utf-8", data)
}

// GetMyState reads a JSON state file for the current user.
func (h *Handlers) GetMyState(c echo.Context) error {
	name := c.QueryParam("name")
	if name == "" || strings.ContainsAny(name, "/\\..") {
		return echo.NewHTTPError(http.StatusBadRequest, "name is required and must be a simple identifier")
	}

	statePath := filepath.Join(h.meDir(c), name+".json")
	data, err := os.ReadFile(statePath)
	if err != nil {
		if os.IsNotExist(err) {
			return c.JSON(http.StatusOK, map[string]any{})
		}
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to read state")
	}

	c.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	return c.Blob(http.StatusOK, "application/json; charset=utf-8", data)
}

// PutMyState writes a JSON state file for the current user.
func (h *Handlers) PutMyState(c echo.Context) error {
	name := c.QueryParam("name")
	if name == "" || strings.ContainsAny(name, "/\\..") {
		return echo.NewHTTPError(http.StatusBadRequest, "name is required and must be a simple identifier")
	}

	const maxBody = 512 << 10 // 512 KB
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxBody+1))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to read body")
	}
	if len(body) > maxBody {
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "state exceeds 512 KB")
	}

	var check json.RawMessage
	if err := json.Unmarshal(body, &check); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "body must be valid JSON")
	}

	dir := h.meDir(c)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create state directory")
	}

	statePath := filepath.Join(dir, name+".json")
	if err := os.WriteFile(statePath, body, 0o644); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to write state")
	}

	return c.NoContent(http.StatusNoContent)
}
