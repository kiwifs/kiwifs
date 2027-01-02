package api

import (
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kiwifs/kiwifs/internal/analytics"
	"github.com/kiwifs/kiwifs/internal/claims"
	"github.com/kiwifs/kiwifs/internal/comments"
	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/d2render"
	"github.com/kiwifs/kiwifs/internal/dataview"
	"github.com/kiwifs/kiwifs/internal/draft"
	"github.com/kiwifs/kiwifs/internal/events"
	"github.com/kiwifs/kiwifs/internal/importer"
	"github.com/kiwifs/kiwifs/internal/janitor"
	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/pipeline"
	"github.com/kiwifs/kiwifs/internal/rbac"
	"github.com/kiwifs/kiwifs/internal/search"
	"github.com/kiwifs/kiwifs/internal/similar"
	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/kiwifs/kiwifs/internal/vectorstore"
	"github.com/kiwifs/kiwifs/internal/versioning"
	"github.com/kiwifs/kiwifs/internal/webhooks"
	"github.com/labstack/echo/v4"
	"golang.org/x/sync/singleflight"
)

var sseHeartbeat = 15 * time.Second

type Handlers struct {
	store        storage.Storage
	versioner    versioning.Versioner
	searcher     search.Searcher
	linker       links.Linker
	hub          *events.Hub
	pipe         *pipeline.Pipeline
	vectors      *vectorstore.Service
	dv           *dataview.Executor
	viewReg      *dataview.Registry
	similar      *similar.Index
	comments     *comments.Store
	shares       *rbac.ShareStore
	assets       config.AssetsConfig
	ui           config.UIConfig
	root         string
	publicURL    string
	linkResolver *links.Resolver
	spaceName    string
	spaces       LinkSpaces

	janitorSched     *janitor.Scheduler
	janitorStaleDays int

	memoryEpisodesPrefix string

	webhookStore *webhooks.Store
	claimStore   *claims.Store
	draftMgr     *draft.Manager

	auditLogger    *AuditLogger   // B.3: audit log support
	cfg            *config.Config // B.1: for space info/visibility
	connStore      *importer.ConnectionStore
	publishMetrics *rbac.PublishMetricsStore

	schemaReload func()

	backupStatusFn func() any
	protocolHealth []ProtocolHealthProbe

	analyticsWriter *analytics.Writer

	rawSigner    *rawSigner
	authEnforced func() bool

	graphCache atomic.Pointer[graphResponse]
	graphGroup singleflight.Group

	memoryCache atomic.Value // *memoryCacheEntry
	memoryGroup singleflight.Group

	d2Once sync.Once
	d2     *d2render.Renderer

	treeMu    sync.Mutex
	treeGen   uint64
	treeCache map[string]treeCacheEntry
	treeGroup singleflight.Group
}

func (h *Handlers) invalidateGraphCache() {
	h.graphCache.Store(nil)
}

type backupStatusResponse struct {
	Enabled bool `json:"enabled" example:"true"`
	Status  any  `json:"status,omitempty"`
}

// BackupStatus godoc
//
//	@Summary		Get backup and synchronization status
//	@Description	Retrieves the status of the repository backup and synchronization process, if enabled.
//	@Tags			health
//	@Security		BearerAuth
//	@Produce		json
//	@Success		200		{object}	backupStatusResponse
//	@Router			/api/kiwi/backup/status [get]
//	@Router			/api/kiwi/sync/status [get]
func (h *Handlers) BackupStatus(c echo.Context) error {
	if h.backupStatusFn == nil {
		return c.JSON(http.StatusOK, backupStatusResponse{Enabled: false})
	}
	status := h.backupStatusFn()
	return c.JSON(http.StatusOK, backupStatusResponse{Enabled: true, Status: status})
}

type treeEntry struct {
	Path      string       `json:"path"`
	Name      string       `json:"name"`
	IsDir     bool         `json:"isDir"`
	Size      int64        `json:"size,omitempty"`
	Permalink string       `json:"permalink,omitempty"`
	Children  []*treeEntry `json:"children,omitempty"`
}

const maxTreeDepth = 20

func detectContentType(path string, content []byte) string {
	ext := strings.ToLower(filepath.Ext(path))
	if ext == ".md" || ext == ".markdown" {
		return "text/markdown; charset=utf-8"
	}
	ct := mime.TypeByExtension(ext)
	if ct == "" {
		ct = http.DetectContentType(content)
	}
	if ct == "" {
		return "application/octet-stream"
	}
	return ct
}

func mediaType(ct string) string {
	base, _, _ := strings.Cut(ct, ";")
	return strings.TrimSpace(strings.ToLower(base))
}

// isActiveMarkup reports types a browser would render and run script in.
// Workspace files (a kiwi-app's src= HTML among them) are written by anyone
// with write access, so they never execute on the KiwiFS origin; kiwi-app
// runs them inside its sandboxed iframe instead.
func isActiveMarkup(ct string) bool {
	switch base := mediaType(ct); base {
	case "text/html", "text/xml", "application/xml", "text/xsl":
		return true
	default:
		return strings.HasSuffix(base, "+xml")
	}
}

// servedContentType is the type a stored file of type ct is served as.
func servedContentType(ct string) string {
	// SVG keeps its type so <img src> still renders it; the sandbox CSP that
	// serveWorkspaceBlob sends is what stops its script when opened directly.
	if isActiveMarkup(ct) && mediaType(ct) != "image/svg+xml" {
		return "text/plain; charset=utf-8"
	}
	return ct
}

// workspaceBlobCSP applies when a browser opens a stored file as a document;
// <img>, <video> and fetch ignore it. PDFs go without: Chrome's viewer will
// not render a sandboxed document, and the UI embeds PDFs in an iframe.
const workspaceBlobCSP = "sandbox; default-src 'none'; style-src 'unsafe-inline'"

// serveWorkspaceBlob writes a stored file's bytes. Every route that serves
// workspace files goes through it.
func serveWorkspaceBlob(c echo.Context, path string, content []byte) error {
	ct := servedContentType(detectContentType(path, content))
	hdr := c.Response().Header()
	hdr.Set("X-Content-Type-Options", "nosniff")
	if mediaType(ct) != "application/pdf" {
		hdr.Set("Content-Security-Policy", workspaceBlobCSP)
	}
	return c.Blob(http.StatusOK, ct, content)
}

func parseIntParam(c echo.Context, name string, fallback int) int {
	raw := c.QueryParam(name)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return n
}
