package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	pathpkg "path"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/kiwifs/kiwifs/internal/analytics"
	"github.com/kiwifs/kiwifs/internal/claims"
	"github.com/kiwifs/kiwifs/internal/comments"
	"github.com/kiwifs/kiwifs/internal/config"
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
	"github.com/kiwifs/kiwifs/internal/tracing"
	"github.com/kiwifs/kiwifs/internal/vectorstore"
	"github.com/kiwifs/kiwifs/internal/webhooks"
	"github.com/kiwifs/kiwifs/internal/webui"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"

	"github.com/kiwifs/kiwifs/docs"
	echoSwagger "github.com/swaggo/echo-swagger"
)

type ServerOption func(*Server)

func WithWebhookStore(store *webhooks.Store) ServerOption {
	return func(s *Server) { s.webhookStore = store }
}

func WithClaimStore(store *claims.Store) ServerOption {
	return func(s *Server) { s.claimStore = store }
}

func WithSchemaReload(fn func()) ServerOption {
	return func(s *Server) { s.schemaReload = fn }
}

func WithDraftManager(mgr *draft.Manager) ServerOption {
	return func(s *Server) { s.draftMgr = mgr }
}

func WithAuditLogger(al *AuditLogger) ServerOption {
	return func(s *Server) { s.auditLogger = al }
}

func WithBackupStatus(fn func() any) ServerOption {
	return func(s *Server) { s.backupStatusFn = fn }
}

func WithProtocolHealth(probes []ProtocolHealthProbe) ServerOption {
	return func(s *Server) { s.protocolHealth = probes }
}

func WithMCPHandler(handler http.Handler) ServerOption {
	return func(s *Server) { s.mcpHandler = handler }
}

func (s *Server) SetBackupStatus(fn func() any) {
	s.backupStatusFn = fn
	if s.handlers != nil {
		s.handlers.backupStatusFn = fn
	}
}

func (s *Server) SetProtocolHealth(probes []ProtocolHealthProbe) {
	s.protocolHealth = probes
	if s.handlers != nil {
		s.handlers.protocolHealth = probes
	}
}

func (s *Server) SetMCPHandler(handler http.Handler) {
	if handler == nil || s.mcpHandler != nil {
		return
	}
	s.mcpHandler = handler
	s.mountMCP()
}

// mountMCP serves MCP behind the REST API's auth: its tools read and write
// the whole tree, so a key that can't do the same over REST can't use it.
func (s *Server) mountMCP() {
	s.echo.Any("/mcp", echo.WrapHandler(s.mcpHandler), s.FullAccessMiddleware(), withLinkAuth)
}

type ProtocolHealthProbe struct {
	Name    string
	Enabled bool
	Addr    string
	Port    int
	Check   func(context.Context) error
}

func NewTCPProtocolHealthProbe(name string, enabled bool, addr string, port int, timeout time.Duration) ProtocolHealthProbe {
	return ProtocolHealthProbe{
		Name:    name,
		Enabled: enabled,
		Addr:    addr,
		Port:    port,
		Check: func(ctx context.Context) error {
			dialer := net.Dialer{Timeout: timeout}
			conn, err := dialer.DialContext(ctx, "tcp", addr)
			if err != nil {
				return err
			}
			_ = conn.Close()
			return nil
		},
	}
}

type Server struct {
	cfg          *config.Config
	pipe         *pipeline.Pipeline
	vectors      *vectorstore.Service
	comments     *comments.Store
	shares       *rbac.ShareStore
	linkResolver *links.Resolver
	emitter      tracing.Emitter
	echo         *echo.Echo

	webhookStore   *webhooks.Store
	claimStore     *claims.Store
	draftMgr       *draft.Manager
	schemaReload   func()
	auditLogger    *AuditLogger
	backupStatusFn func() any
	protocolHealth []ProtocolHealthProbe
	handlers       *Handlers
	mcpHandler     http.Handler

	janitorSched  *janitor.Scheduler
	janitorCancel context.CancelFunc

	syncSched  *importer.SyncScheduler
	syncCancel context.CancelFunc

	analyticsWriter *analytics.Writer

	auth      atomic.Pointer[liveAuth]
	rawSigner *rawSigner
}

type liveAuth struct {
	typ    string
	global string
	keys   []config.APIKeyEntry
	oidc   *lazyOIDC
}

// oidcRetryInterval bounds how often a failed OIDC discovery is retried;
// until one succeeds every request is rejected rather than let through.
const oidcRetryInterval = 30 * time.Second

type lazyOIDC struct {
	issuer   string
	clientID string

	mu      sync.Mutex
	mw      echo.MiddlewareFunc
	lastTry time.Time
}

func (o *lazyOIDC) middleware() echo.MiddlewareFunc {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.mw != nil || o.issuer == "" || (!o.lastTry.IsZero() && time.Since(o.lastTry) < oidcRetryInterval) {
		return o.mw
	}
	o.lastTry = time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := oidc.NewProvider(ctx, o.issuer)
	if err != nil {
		log.Printf("warning: OIDC provider setup failed (%v) — rejecting requests until it succeeds", err)
		return nil
	}
	o.mw = oidcMiddleware(p.Verifier(&oidc.Config{ClientID: o.clientID}))
	return o.mw
}

func (s *Server) SetJanitorScheduler(sched *janitor.Scheduler) {
	s.janitorSched = sched
}

func NewServer(
	cfg *config.Config,
	pipe *pipeline.Pipeline,
	vectors *vectorstore.Service,
	cstore *comments.Store,
	shares *rbac.ShareStore,
	lr *links.Resolver,
	em tracing.Emitter,
	opts ...ServerOption,
) *Server {
	if em == nil {
		em = tracing.NoopEmitter{}
	}
	s := &Server{
		cfg:          cfg,
		pipe:         pipe,
		vectors:      vectors,
		comments:     cstore,
		shares:       shares,
		linkResolver: lr,
		emitter:      em,
		echo:         echo.New(),
		rawSigner:    newRawSigner(),
	}
	for _, o := range opts {
		o(s)
	}
	s.echo.HideBanner = true
	s.echo.HidePort = true
	s.echo.HTTPErrorHandler = sanitizingErrorHandler
	s.setupMiddleware()
	s.setupRoutes()
	return s
}

func sanitizingErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	code := http.StatusInternalServerError
	var public any = "internal server error"
	if he, ok := err.(*echo.HTTPError); ok {
		code = he.Code
		if code < 500 {
			public = he.Message
		} else {
			log.Printf("api 5xx %s %s: %v", c.Request().Method, c.Request().URL.Path, he.Message)
		}
	} else {
		log.Printf("api error %s %s: %v", c.Request().Method, c.Request().URL.Path, err)
	}
	if c.Request().Method == http.MethodHead {
		_ = c.NoContent(code)
		return
	}
	_ = c.JSON(code, map[string]any{"error": public})
}

func (s *Server) Hub() *events.Hub { return s.pipe.Hub }

func (s *Server) setupMiddleware() {
	s.echo.Use(middleware.LoggerWithConfig(middleware.LoggerConfig{
		Format: "${time_rfc3339} ${method} ${uri} ${status} ${latency_human} ${bytes_in}b in ${bytes_out}b out\n",
		Skipper: func(c echo.Context) bool {
			p := c.Path()
			return p == "/health" || p == "/healthz" || p == "/readyz" || p == "/metrics"
		},
	}))
	if s.cfg.Tracing.IsEnabled() {
		s.echo.Use(apiTracingMiddleware(s.emitter))
	}

	// B.6 — Config-driven CORS. If [server.cors] has allowed_origins,
	// use that. Otherwise fall back to [server.cors_origins] (legacy)
	// and the corsOriginAllowed() heuristic.
	corsAllowHeaders := []string{"Content-Type", "Authorization", "If-Match", "X-Actor", "X-Provenance"}
	corsExposeHeaders := []string{"ETag", "Last-Modified", "X-Permalink"}
	corsMethods := []string{http.MethodGet, http.MethodPut, http.MethodPost, http.MethodDelete, http.MethodOptions}

	corsCfg := s.cfg.Server.CORS
	if len(corsCfg.AllowedMethods) > 0 {
		corsMethods = corsCfg.AllowedMethods
	}
	maxAge := 3600
	if corsCfg.MaxAge > 0 {
		maxAge = corsCfg.MaxAge
	}

	corsConfig := middleware.CORSConfig{
		AllowOriginFunc: s.corsOriginAllowed,
		AllowMethods:    corsMethods,
		AllowHeaders:    corsAllowHeaders,
		ExposeHeaders:   corsExposeHeaders,
		MaxAge:          maxAge,
	}
	if corsCfg.AllowCredentials != nil {
		corsConfig.AllowCredentials = *corsCfg.AllowCredentials
	}
	s.echo.Use(middleware.CORSWithConfig(corsConfig))

	s.echo.Use(middleware.Recover())
	s.echo.Use(middleware.BodyLimit("110M"))

	// B.4 — Configurable rate limiting keyed on token hash (or IP for
	// unauthenticated requests). Only enabled when [server.rate_limit]
	// is explicitly configured with requests_per_minute > 0.
	if ratePerMin := s.cfg.Server.RateLimit.RequestsPerMinute; ratePerMin > 0 {
		burstSize := s.cfg.Server.RateLimit.BurstSize
		if burstSize <= 0 {
			burstSize = 50
		}
		ratePerSecond := float64(ratePerMin) / 60.0

		s.echo.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
			Skipper: func(c echo.Context) bool {
				p := c.Path()
				return p == "/health" || p == "/healthz" || p == "/readyz" || p == "/metrics"
			},
			Store: middleware.NewRateLimiterMemoryStoreWithConfig(middleware.RateLimiterMemoryStoreConfig{
				Rate:      rate.Limit(ratePerSecond),
				Burst:     burstSize,
				ExpiresIn: 3 * time.Minute,
			}),
			IdentifierExtractor: func(c echo.Context) (string, error) {
				if auth := c.Request().Header.Get("Authorization"); len(auth) > 7 {
					h := sha256.Sum256([]byte(auth[7:]))
					return fmt.Sprintf("tok:%x", h[:8]), nil
				}
				return c.RealIP(), nil
			},
			DenyHandler: func(c echo.Context, _ string, _ error) error {
				c.Response().Header().Set("Retry-After", "60")
				return echo.NewHTTPError(http.StatusTooManyRequests, "rate limit exceeded")
			},
		}))
	}

	// B.3 — Audit log middleware (after auth sets X-Actor).
	if s.auditLogger != nil {
		s.echo.Use(auditMiddleware(s.auditLogger))
	}
}

func (s *Server) authMiddleware() echo.MiddlewareFunc {
	s.installAuth(&s.cfg.Auth)
	return s.authenticate(false)
}

// AuthMiddleware applies this server's [auth] to routes mounted outside it,
// such as the multi-space router's /api/spaces.
func (s *Server) AuthMiddleware() echo.MiddlewareFunc {
	return s.authenticate(false)
}

// FullAccessMiddleware guards routes that reach the whole knowledge base or
// server (MCP, creating and deleting spaces). It ignores [space] visibility
// and refuses read-only keys and keys limited to a space or prefix.
func (s *Server) FullAccessMiddleware() echo.MiddlewareFunc {
	return s.authenticate(true)
}

func (s *Server) authenticate(fullAccess bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		if fullAccess {
			inner := next
			next = func(c echo.Context) error {
				if c.Get(keyPathScopeCtxKey) != nil || c.Get(keyScopeCtxKey) == "read" {
					return echo.NewHTTPError(http.StatusForbidden, "this endpoint needs a key with write access to the whole knowledge base")
				}
				return inner(c)
			}
		}
		return func(c echo.Context) error {
			la := s.auth.Load()
			if la == nil {
				return next(c)
			}

			// B.1: visibility-based auth bypass for read requests.
			// Read live from s.cfg so that PUT /space/visibility
			// takes effect immediately without an auth reload.
			method := c.Request().Method
			if !fullAccess && (method == http.MethodGet || method == http.MethodHead) {
				vis := s.cfg.Space.Visibility
				switch vis {
				case "public":
					// All reads are open
					c.Request().Header.Set("X-Actor", "anonymous")
					return next(c)
				case "unlisted":
					// Only direct file reads are open; tree/search/listing are auth-required
					p := c.Request().URL.Path
					isFileRead := strings.HasSuffix(p, "/file") || strings.HasSuffix(p, "/peek") || strings.HasSuffix(p, "/section")
					if isFileRead && c.QueryParam("path") != "" {
						c.Request().Header.Set("X-Actor", "anonymous")
						return next(c)
					}
				}
			}

			switch la.typ {
			case "apikey":
				if la.global == "" {
					return next(c)
				}
				return apiKeyHandler(la.global)(next)(c)
			case "perspace":
				if len(la.keys) == 0 {
					return next(c)
				}
				return perSpaceKeyHandler(la.keys)(next)(c)
			case "oidc":
				mw := la.oidc.middleware()
				if mw == nil {
					return echo.NewHTTPError(http.StatusServiceUnavailable, "OIDC authentication is unavailable")
				}
				return mw(next)(c)
			}
			return next(c)
		}
	}
}

func (s *Server) ReloadAuth(cfg *config.AuthConfig) {
	s.installAuth(cfg)
	log.Printf("auth: reloaded (type=%s)", cfg.Type)
}

func (s *Server) installAuth(cfg *config.AuthConfig) {
	next := &liveAuth{typ: cfg.Type, global: cfg.APIKey, keys: cfg.APIKeys}
	if cfg.Type == "oidc" {
		cur := s.auth.Load()
		if cur != nil && cur.oidc != nil && cur.oidc.issuer == cfg.OIDC.Issuer && cur.oidc.clientID == cfg.OIDC.ClientID {
			next.oidc = cur.oidc
		} else {
			next.oidc = &lazyOIDC{issuer: cfg.OIDC.Issuer, clientID: cfg.OIDC.ClientID}
			if cfg.OIDC.Issuer == "" {
				log.Printf("warning: auth.type = \"oidc\" without [auth.oidc] issuer — rejecting every request")
			} else {
				next.oidc.middleware()
			}
		}
	}
	s.auth.Store(next)
}

func (s *Server) setupRoutes() {
	// Build the dataview executor, auto-indexer, and view registry if the
	// search backend is SQLite.
	var dvExec *dataview.Executor
	var viewReg *dataview.Registry
	var simIdx *similar.Index
	if sq, ok := s.pipe.Searcher.(*search.SQLite); ok {
		readDB := sq.ReadDB()
		writeDB := sq.WriteDB()
		// Nearest-neighbour profiles read the same frontmatter index as
		// DQL, so they live and die with the SQLite backend too.
		if profiles := similar.ProfilesFromConfig(s.cfg.Similarity); len(profiles) > 0 {
			idx, serr := similar.New(readDB, profiles)
			if serr != nil {
				log.Printf("api: similarity disabled: %v", serr)
			} else {
				simIdx = idx
			}
		}
		dvExec = dataview.NewExecutor(readDB)
		ai := dataview.NewAutoIndexer(writeDB, readDB, s.cfg.Dataview.MaxAutoIndexes)
		dvExec.SetAutoIndexer(ai)

		timeout, _ := time.ParseDuration(s.cfg.Dataview.QueryTimeout)
		if timeout == 0 {
			timeout = 5 * time.Second
		}
		maxRows := s.cfg.Dataview.MaxScanRows
		if maxRows == 0 {
			maxRows = 10000
		}
		dvExec.SetLimits(maxRows, timeout)

		viewReg = dataview.NewRegistry(dvExec, s.pipe.Store)
		_ = viewReg.Scan(context.Background())
	}

	connStore, err := importer.NewConnectionStore(s.pipe.Store.AbsPath(""))
	if err != nil {
		log.Printf("api: init connection store: %v (import connections disabled)", err)
	}

	// Initialize sync scheduler for auto-sync connections
	if connStore != nil {
		buildSrc := func(conn *importer.ConnectionMeta) (importer.Source, error) {
			return buildSourceFromConnection(conn)
		}
		s.syncSched = importer.NewSyncScheduler(connStore, s.pipe, buildSrc)
	}

	publishMetrics, pmErr := rbac.NewPublishMetricsStore(s.pipe.Store.AbsPath(""))
	if pmErr != nil {
		log.Printf("api: init publish metrics: %v (view counts disabled)", pmErr)
	}

	// Initialize analytics writer if SQLite backend is available.
	if sq, ok := s.pipe.Searcher.(*search.SQLite); ok {
		w := analytics.NewWriter(sq.WriteDB())
		s.analyticsWriter = w
	}

	h := &Handlers{
		store:                s.pipe.Store,
		versioner:            s.pipe.Versioner,
		searcher:             s.pipe.Searcher,
		linker:               s.pipe.Linker,
		hub:                  s.pipe.Hub,
		pipe:                 s.pipe,
		vectors:              s.vectors,
		dv:                   dvExec,
		viewReg:              viewReg,
		similar:              simIdx,
		comments:             s.comments,
		shares:               s.shares,
		assets:               s.cfg.Assets,
		ui:                   s.cfg.UI,
		root:                 s.pipe.Store.AbsPath(""),
		janitorSched:         s.janitorSched,
		janitorStaleDays:     s.cfg.Janitor.StaleDays,
		memoryEpisodesPrefix: s.cfg.Memory.EpisodesPathPrefix,
		publicURL:            s.cfg.ResolvedPublicURL(),
		linkResolver:         s.linkResolver,
		webhookStore:         s.webhookStore,
		claimStore:           s.claimStore,
		draftMgr:             s.draftMgr,
		auditLogger:          s.auditLogger,
		cfg:                  s.cfg,
		connStore:            connStore,
		publishMetrics:       publishMetrics,
		schemaReload:         s.schemaReload,
		backupStatusFn:       s.backupStatusFn,
		protocolHealth:       s.protocolHealth,
		analyticsWriter:      s.analyticsWriter,
		rawSigner:            s.rawSigner,
		authEnforced:         s.authEnforced,
	}
	s.handlers = h
	prev := s.pipe.OnInvalidate
	s.pipe.OnInvalidate = func() {
		if prev != nil {
			prev()
		}
		h.invalidateGraphCache()
		h.invalidateMemoryCache()
		h.invalidateTreeCache()
	}

	if viewReg != nil {
		s.pipe.OnPathChange = func(path string) {
			viewReg.OnWrite(path)
		}
	}

	s.echo.GET("/health", h.Health)
	s.echo.GET("/healthz", h.Healthz)
	s.echo.GET("/readyz", h.Readyz)
	s.echo.GET("/metrics", h.Metrics)
	s.echo.GET("/api/docs", func(c echo.Context) error {
		return c.Redirect(http.StatusMovedPermanently, "/api/docs/index.html")
	})
	s.echo.GET("/api/docs/", func(c echo.Context) error {
		return c.Redirect(http.StatusMovedPermanently, "/api/docs/index.html")
	})
	s.echo.GET("/api/docs/*", echoSwagger.WrapHandler)
	s.echo.GET("/api/openapi.json", func(c echo.Context) error {
		doc := docs.SwaggerInfo.ReadDoc()
		return c.JSONBlob(http.StatusOK, []byte(doc))
	})

	api := s.echo.Group("/api/kiwi")
	authMW := s.authMiddleware()
	api.Use(authMW)
	api.GET("/changes", h.Changes)
	api.GET("/tree", h.Tree)
	api.GET("/file", h.ReadFile)
	api.GET("/me/note", h.ReadMyNote)
	api.GET("/me/state", h.GetMyState)
	api.PUT("/me/state", h.PutMyState)
	api.GET("/readlink", h.Readlink)
	api.PUT("/file", h.WriteFile)
	api.PATCH("/file", h.PatchFile)
	api.PATCH("/file/frontmatter", h.PatchFrontmatter)
	api.DELETE("/file", h.DeleteFile)
	api.GET("/trash", h.ListTrash)
	api.POST("/trash/restore", h.RestoreTrash)
	api.DELETE("/trash/:id", h.PurgeTrashItem)
	api.POST("/rename", h.RenameFile)
	api.POST("/rename-dir", h.RenameDir)
	api.POST("/bulk", h.BulkWrite)
	api.POST("/file/append", h.AppendFile)
	api.POST("/assets", h.UploadAsset)
	api.POST("/resolve-links", h.ResolveLinks)
	api.GET("/search", h.Search)
	api.GET("/search/verified", h.VerifiedSearch)
	api.POST("/search/semantic", h.SemanticSearch)
	api.GET("/search/semantic", h.SemanticSearch)
	api.GET("/meta", h.Meta)
	api.GET("/stale", h.StalePages)
	api.GET("/contradictions", h.Contradictions)
	api.GET("/versions", h.Versions)
	api.GET("/version", h.Version)
	api.GET("/diff", h.Diff)
	api.GET("/blame", h.Blame)
	api.GET("/events", h.Events)
	api.GET("/backlinks", h.Backlinks)
	api.GET("/graph", h.Graph)
	api.GET("/toc", h.ToC)
	api.GET("/templates", h.ListTemplates)
	api.GET("/template", h.ReadTemplate)
	api.GET("/comments", h.ListComments)
	api.POST("/comments", h.AddComment)
	api.DELETE("/comments/:id", h.DeleteComment)
	api.PATCH("/comments/:id", h.ResolveComment)
	api.GET("/theme", h.GetTheme)
	api.PUT("/theme", h.PutTheme)
	api.GET("/theme/presets", h.GetThemePresets)
	api.GET("/editor/slash-commands", h.GetEditorSlashCommands)
	api.GET("/widgets/reference", h.WidgetReference)
	api.GET("/custom.css", h.GetCustomCSS)
	api.GET("/keybindings", h.GetKeybindings)
	api.GET("/preferences", h.GetPreferences)
	api.PUT("/preferences", h.PutPreferences)
	api.GET("/ui-config", h.UIConfig)
	api.GET("/recent-pages", h.RecentPages)
	api.GET("/janitor", h.Janitor)
	api.GET("/memory/report", h.MemoryReport)
	api.GET("/query", h.Query)
	api.GET("/query/aggregate", h.QueryAggregate)
	api.POST("/view/refresh", h.ViewRefresh)
	api.POST("/import", h.Import)
	api.POST("/import/upload", h.ImportUpload)
	api.POST("/import/browse", h.ImportBrowse)
	api.POST("/import/preview", h.ImportPreview)
	api.POST("/import/infer-fields", h.ImportInferFields)
	api.GET("/import/connections", h.ListConnections)
	api.POST("/import/connections", h.SaveConnection)
	api.DELETE("/import/connections/:id", h.DeleteConnection)
	api.POST("/import/connections/:id/run", h.RunConnection)
	api.POST("/import/connections/:id/sync", h.ToggleSync)
	api.GET("/import/sync/status", h.SyncStatus)
	api.GET("/import/sources", h.ImportSources)
	api.POST("/import/airbyte/spec", h.ImportAirbyteSpec)
	api.POST("/import/airbyte/check", h.ImportAirbyteCheck)
	api.POST("/import/airbyte/discover", h.ImportAirbyteDiscover)
	api.POST("/import/airbyte-cloud/check", h.ImportAirbyteCloudCheck)
	api.POST("/import/airbyte-cloud/discover", h.ImportAirbyteCloudDiscover)
	api.GET("/import/airbyte-cloud/connections", h.ImportAirbyteCloudConnections)
	api.POST("/import/airbyte-cloud/sync", h.ImportAirbyteCloudSync)
	api.GET("/export", h.Export)
	api.POST("/export/document", h.ExportDocument)
	api.GET("/analytics", h.Analytics)
	api.GET("/analytics/failed-searches", h.FailedSearches)
	api.GET("/analytics/views", h.PageViews)
	api.GET("/analytics/overview", h.AnalyticsOverview)
	api.GET("/analytics/views/v2", h.AnalyticsViews)
	api.GET("/analytics/searches", h.AnalyticsSearches)
	api.GET("/analytics/trends", h.AnalyticsTrends)
	api.GET("/analytics/content-gaps", h.AnalyticsContentGaps)
	api.POST("/analytics/content-gaps/dismiss", h.AnalyticsDismissContentGap)
	api.GET("/analytics/sources", h.AnalyticsSources)
	api.POST("/lint", h.Lint)
	api.GET("/links/broken", h.BrokenLinks)
	api.GET("/links/orphans", h.Orphans)
	api.POST("/refactor/fix-broken", h.FixBrokenLinks)
	api.POST("/refactor/plan", h.RefactorPlan)
	api.POST("/refactor/apply", h.RefactorApply)
	api.POST("/refactor/revert", h.RefactorRevert)
	api.POST("/refactor/approve", h.RefactorApprove)
	api.GET("/refactor/raw-moves", h.RefactorRawMoves)
	api.GET("/refactor/pending", h.RefactorPending)
	api.POST("/refactor/from-workspace-edit", h.RefactorFromWorkspaceEdit)
	api.POST("/refactor/script", h.RefactorScript)
	api.GET("/health-check", h.HealthCheck)
	api.GET("/context", h.Context)
	api.GET("/rules", h.Rules)
	api.PUT("/rules", h.PutRules)
	api.GET("/suggestions", h.Suggestions)
	api.GET("/similar", h.Similar)
	api.GET("/embeddings", h.Embeddings)
	api.GET("/graph/analytics", h.GraphAnalytics)
	api.GET("/graph/centrality", h.GraphCentrality)
	api.GET("/graph/communities", h.GraphCommunities)
	api.GET("/graph/path", h.GraphPath)
	api.POST("/clip", h.Clip)
	api.GET("/timeline", h.Timeline)
	api.GET("/feed.xml", h.FeedAtom)
	api.GET("/feed.json", h.FeedJSON)
	api.GET("/backup/status", h.BackupStatus)
	api.GET("/sync/status", h.BackupStatus)
	api.GET("/peek", h.Peek)
	api.GET("/section", h.SectionRead)
	api.GET("/graph/walk", h.GraphWalk)
	api.POST("/ingest", h.Ingest)
	api.GET("/velocity", h.Velocity)
	api.POST("/eval", h.Eval)
	api.GET("/render/d2", h.RenderD2)
	api.POST("/render/d2", h.RenderD2)
	api.POST("/brief", h.Brief)
	api.POST("/recall", h.Recall)
	api.POST("/webhooks", h.CreateWebhook)
	api.GET("/webhooks", h.ListWebhooks)
	api.DELETE("/webhooks/:id", h.DeleteWebhook)
	api.GET("/schemas", h.ListSchemas)
	api.GET("/schemas/:type", h.GetSchema)
	api.PUT("/schemas/:type", h.PutSchema)

	api.POST("/claim", h.ClaimTask)
	api.DELETE("/claim", h.ReleaseTask)
	api.GET("/claims", h.ListClaims)

	api.POST("/share", h.CreateShareLink)
	api.GET("/share", h.ListShareLinks)
	api.DELETE("/share/:id", h.RevokeShareLink)

	// Publish lifecycle endpoints
	api.POST("/publish", h.Publish)
	api.POST("/publish/bulk", h.PublishBulk)
	api.POST("/unpublish", h.Unpublish)
	api.POST("/unpublish/bulk", h.UnpublishBulk)
	api.GET("/publish/status", h.PublishStatus)
	api.GET("/publish/list", h.PublishedPages)

	// B.1: Space info & visibility endpoints
	api.GET("/space/info", h.SpaceInfo)
	api.PUT("/space/visibility", h.UpdateVisibility)

	// B.3: Audit log endpoint
	api.GET("/audit", h.AuditEndpoint)

	// Views (Bases) endpoints
	api.GET("/views", h.ListViews)
	api.GET("/views/:name", h.GetView)
	api.PUT("/views/:name", h.SaveView)
	api.DELETE("/views/:name", h.DeleteView)
	api.GET("/views/:name/execute", h.ExecuteView)

	// Canvas endpoints
	api.GET("/canvases", h.ListCanvas)
	api.GET("/canvas", h.ReadCanvas)
	api.PUT("/canvas", h.WriteCanvas)
	api.DELETE("/canvas", h.DeleteCanvas)
	api.PATCH("/canvas", h.PatchCanvas)
	api.GET("/canvas/query", h.QueryCanvas)
	api.POST("/canvas/auto-layout", h.AutoLayoutCanvas)
	api.POST("/canvas/generate", h.GenerateCanvas)

	// Workflow endpoints
	api.GET("/workflows", h.ListWorkflows)
	api.GET("/workflows/:name", h.GetWorkflow)
	api.PUT("/workflows/:name", h.SaveWorkflow)
	api.DELETE("/workflows/:name", h.DeleteWorkflow)
	api.POST("/workflow/assign", h.AssignWorkflow)
	api.POST("/workflow/advance", h.AdvanceWorkflow)
	api.POST("/workflow/reorder", h.ReorderCard)
	api.GET("/workflow/board/:workflow", h.WorkflowBoard)

	draftGrp := api.Group("/drafts")
	draftGrp.POST("", h.CreateDraft)
	draftGrp.GET("", h.ListDrafts)
	draftGrp.GET("/:id", h.GetDraft)
	draftGrp.GET("/:id/diff", h.DraftDiff)
	draftGrp.POST("/:id/merge", h.MergeDraft)
	draftGrp.DELETE("/:id", h.DiscardDraft)
	draftGrp.GET("/:id/file", h.DraftReadFile)
	draftGrp.PUT("/:id/file", h.DraftWriteFile)
	draftGrp.DELETE("/:id/file", h.DraftDeleteFile)
	draftGrp.GET("/:id/tree", h.DraftTree)

	s.echo.GET("/api/kiwi/public/:token", h.PublicPage)
	s.echo.GET("/api/kiwi/public/file", h.PublicFile)
	s.echo.GET("/api/kiwi/public/tree", h.PublicTree)

	s.echo.GET("/p/*", h.PublishedPage)

	api.GET("/raw-sign", h.SignRawURL)
	rawMW := s.rawAccess(h, authMW)
	s.echo.GET("/raw/*", h.ServeRawFile, rawMW)
	// Space routing only rewrites /api/kiwi/{space}/..., so the UI uses this
	// alias to reach assets in a non-primary space.
	s.echo.GET("/api/kiwi/raw/*", h.ServeRawFile, rawMW)

	// llms.txt (llmstxt.org) sits at the root, not under /api/kiwi: agents that
	// have never heard of MCP look for it by convention at a fixed path.
	s.echo.GET("/llms.txt", h.LLMsTxt)
	s.echo.GET("/llms-full.txt", h.LLMsFullTxt)

	if s.mcpHandler != nil {
		s.mountMCP()
	}

	webui.SetBranding(s.cfg.UI.Branding)
	uiHandler := webui.Handler()
	s.echo.GET("/", uiHandler)
	s.echo.GET("/*", uiHandler)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.echo.ServeHTTP(w, r)
}

func (s *Server) Start(addr string) error {
	if s.janitorSched != nil {
		ctx, cancel := context.WithCancel(context.Background())
		s.janitorCancel = cancel
		s.janitorSched.Start(ctx)
	}
	if s.syncSched != nil {
		ctx, cancel := context.WithCancel(context.Background())
		s.syncCancel = cancel
		s.syncSched.Start(ctx)
	}
	if s.analyticsWriter != nil {
		s.analyticsWriter.Start()
	}
	return s.echo.Start(addr)
}

func (s *Server) Shutdown(ctx context.Context) error {
	if s.janitorCancel != nil {
		s.janitorCancel()
	}
	if s.janitorSched != nil {
		s.janitorSched.Stop()
	}
	if s.syncCancel != nil {
		s.syncCancel()
	}
	if s.syncSched != nil {
		s.syncSched.Stop()
	}
	// Flush remaining analytics events before the DB connection closes.
	if s.analyticsWriter != nil {
		s.analyticsWriter.Stop()
	}
	return s.echo.Shutdown(ctx)
}

func (s *Server) corsOriginAllowed(origin string) (bool, error) {
	if isLoopbackOrigin(origin) {
		return true, nil
	}
	if s.cfg.Auth.Type == "" || s.cfg.Auth.Type == "none" {
		return false, nil
	}
	// B.6: merge [server.cors].allowed_origins with legacy cors_origins.
	// If either list contains explicit entries, check against both.
	corsOrigins := s.cfg.Server.CORS.AllowedOrigins
	legacyOrigins := s.cfg.Server.CORSOrigins
	hasExplicit := len(corsOrigins) > 0 || len(legacyOrigins) > 0
	if hasExplicit {
		for _, allowed := range corsOrigins {
			if allowed == "*" {
				return true, nil
			}
			if origin == allowed {
				return true, nil
			}
		}
		for _, allowed := range legacyOrigins {
			if origin == allowed {
				return true, nil
			}
		}
		return false, nil
	}
	return true, nil
}

func isLoopbackOrigin(origin string) bool {
	for _, p := range []string{
		"http://localhost", "https://localhost",
		"http://127.0.0.1", "https://127.0.0.1",
		"http://[::1]", "https://[::1]",
	} {
		if origin == p || strings.HasPrefix(origin, p+":") {
			return true
		}
	}
	return false
}

func apiKeyMiddleware(key string) echo.MiddlewareFunc {
	return apiKeyHandler(key)
}

func apiKeyHandler(key string) echo.MiddlewareFunc {
	expected := []byte("Bearer " + key)
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			got := []byte(c.Request().Header.Get("Authorization"))
			if subtle.ConstantTimeCompare(got, expected) != 1 {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid API key")
			}
			return next(c)
		}
	}
}

// keyPathScopeCtxKey holds a func(path string) bool reporting whether the
// request's API key may touch path. The middleware checks ?path= and known
// request bodies, so handlers that resolve paths from ids (the trash) must
// check this themselves.
const keyPathScopeCtxKey = "kiwi.keyPathScope"

// keyScopeCtxKey holds the per-space key's scope: read, write or admin.
const keyScopeCtxKey = "kiwi.keyScope"

type scopedRouteCheck int

const (
	scopedByQueryPath scopedRouteCheck = iota + 1
	scopedByBody
	scopedByHandler
	scopedNoPaths
)

// scopedKeyRoutes are the only routes a key limited to a space or prefix may
// call, keyed by method and route. Every other route reads or writes paths
// the middleware can't see (search, query, export, publish, ...), so such
// keys are refused there rather than let out of their folder.
var scopedKeyRoutes = map[string]scopedRouteCheck{
	"GET /api/kiwi/backlinks":          scopedByHandler,
	"POST /api/kiwi/resolve-links":     scopedByHandler,
	"GET /api/kiwi/file":               scopedByQueryPath,
	"PUT /api/kiwi/file":               scopedByQueryPath,
	"PATCH /api/kiwi/file":             scopedByQueryPath,
	"DELETE /api/kiwi/file":            scopedByQueryPath,
	"PATCH /api/kiwi/file/frontmatter": scopedByQueryPath,
	"POST /api/kiwi/file/append":       scopedByQueryPath,
	"GET /api/kiwi/tree":               scopedByQueryPath,
	"GET /api/kiwi/readlink":           scopedByQueryPath,
	"GET /api/kiwi/versions":           scopedByQueryPath,
	"GET /api/kiwi/version":            scopedByQueryPath,
	"GET /api/kiwi/diff":               scopedByQueryPath,
	"GET /api/kiwi/blame":              scopedByQueryPath,
	"GET /api/kiwi/peek":               scopedByQueryPath,
	"GET /api/kiwi/section":            scopedByQueryPath,
	"GET /api/kiwi/toc":                scopedByQueryPath,
	"POST /api/kiwi/assets":            scopedByQueryPath,
	"GET /api/kiwi/raw-sign":           scopedByQueryPath,
	"GET /raw/*":                       scopedByQueryPath,
	"GET /api/kiwi/raw/*":              scopedByQueryPath,
	"POST /api/kiwi/bulk":              scopedByBody,
	"POST /api/kiwi/rename":            scopedByBody,
	"POST /api/kiwi/rename-dir":        scopedByBody,
	"POST /api/kiwi/share":             scopedByBody,
	"GET /api/kiwi/trash":              scopedByHandler,
	"POST /api/kiwi/trash/restore":     scopedByHandler,
	"DELETE /api/kiwi/trash/:id":       scopedByHandler,
	// Space names and file counts, for the UI's space switcher.
	"GET /api/spaces":       scopedNoPaths,
	"GET /api/spaces/:name": scopedNoPaths,
}

// adminOnlyRoutes change who can read the server or where its data goes, so
// keys with write scope are refused there. Keys limited to a space or prefix
// never reach them: they aren't in scopedKeyRoutes.
var adminOnlyRoutes = map[string]bool{
	"PUT /api/kiwi/space/visibility": true,
	"POST /api/kiwi/webhooks":        true,
	"GET /api/kiwi/webhooks":         true,
	"DELETE /api/kiwi/webhooks/:id":  true,
	"PUT /api/kiwi/schemas/:type":    true,
	"POST /api/spaces":               true,
	"DELETE /api/spaces/:name":       true,
}

// scopedBodyPaths returns the paths a scopedByBody request targets.
func scopedBodyPaths(route string, body []byte) ([]string, error) {
	var paths []string
	switch route {
	case "POST /api/kiwi/bulk":
		var req bulkRequest
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		for _, f := range req.Files {
			paths = append(paths, f.Path)
		}
	case "POST /api/kiwi/rename", "POST /api/kiwi/rename-dir":
		var req renameRequest
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		paths = append(paths, req.From, req.To)
	case "POST /api/kiwi/share":
		var req createShareRequest
		if err := json.Unmarshal(body, &req); err != nil {
			return nil, err
		}
		paths = append(paths, req.Path)
	}
	return paths, nil
}

// keyScopePath puts a request path in the form keys' spaces and prefixes are
// compared against: cleaned, so "a/../b" can't pass as "a/...", and without
// a leading slash, since keys are configured in either form.
func keyScopePath(p string) string {
	return strings.TrimPrefix(pathpkg.Clean("/"+p), "/")
}

// keyMayTouch reports whether a key limited to space and prefix may touch p.
// The root ("") is outside any restriction.
func keyMayTouch(space, prefix, p string) bool {
	p = keyScopePath(p)
	if space = strings.Trim(space, "/"); space != "" && p != space && !strings.HasPrefix(p, space+"/") {
		return false
	}
	if prefix = strings.TrimPrefix(prefix, "/"); prefix != "" && !strings.HasPrefix(p+"/", prefix) {
		return false
	}
	return true
}

// readOnlyPOSTs are endpoints that take POST only because the request is too
// large or structured for a query string. They change nothing, so a
// read-scoped key may call them.
var readOnlyPOSTs = map[string]bool{
	"/api/kiwi/search/semantic": true,
	"/api/kiwi/recall":          true,
	"/api/kiwi/brief":           true,
	"/api/kiwi/render/d2":       true,
	"/api/kiwi/resolve-links":   true,
}

func perSpaceKeyMiddleware(keys []config.APIKeyEntry) echo.MiddlewareFunc {
	return perSpaceKeyHandler(keys)
}

func perSpaceKeyHandler(keys []config.APIKeyEntry) echo.MiddlewareFunc {
	type entry struct {
		hash   [32]byte
		space  string
		actor  string
		scope  string // B.2: read | write | admin (default: admin)
		prefix string // B.2: path prefix restriction
	}
	km := make(map[[32]byte]entry, len(keys))
	for _, k := range keys {
		h := sha256.Sum256([]byte(k.Key))
		scope := k.Scope
		if scope == "" {
			scope = "admin"
		}
		km[h] = entry{hash: h, space: k.Space, actor: k.Actor, scope: scope, prefix: k.Prefix}
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth := c.Request().Header.Get("Authorization")
			raw, ok := strings.CutPrefix(auth, "Bearer ")
			if !ok || raw == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, "missing bearer token")
			}
			incoming := sha256.Sum256([]byte(raw))
			e, ok := km[incoming]
			if !ok || subtle.ConstantTimeCompare(incoming[:], e.hash[:]) != 1 {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid API key")
			}

			// B.2: enforce scope — read tokens can only GET/HEAD
			method := c.Request().Method
			switch e.scope {
			case "read":
				readOnly := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions ||
					(method == http.MethodPost && readOnlyPOSTs[c.Request().URL.Path])
				if !readOnly {
					return echo.NewHTTPError(http.StatusForbidden, "read-only token cannot perform "+method)
				}
			case "write":
				if adminOnlyRoutes[method+" "+c.Path()] {
					return echo.NewHTTPError(http.StatusForbidden, "this endpoint needs a key with admin scope")
				}
			}
			// "admin" can do everything — no restriction.

			if e.space != "" || e.prefix != "" {
				mayTouch := func(path string) bool { return keyMayTouch(e.space, e.prefix, path) }
				route := method + " " + c.Path()
				switch scopedKeyRoutes[route] {
				case scopedByQueryPath:
					if !mayTouch(c.QueryParam("path")) {
						return echo.NewHTTPError(http.StatusForbidden, "path outside key scope")
					}
				case scopedByBody:
					body, err := io.ReadAll(c.Request().Body)
					if err != nil {
						return echo.NewHTTPError(http.StatusBadRequest, "failed to read body")
					}
					c.Request().Body = io.NopCloser(bytes.NewReader(body))
					paths, err := scopedBodyPaths(route, body)
					if err != nil {
						return echo.NewHTTPError(http.StatusBadRequest, "invalid JSON body")
					}
					for _, p := range paths {
						if !mayTouch(p) {
							return echo.NewHTTPError(http.StatusForbidden, "path outside key scope")
						}
					}
				case scopedByHandler, scopedNoPaths:
				default:
					return echo.NewHTTPError(http.StatusForbidden, "endpoint not available to keys limited to a space or prefix")
				}
				c.Set(keyPathScopeCtxKey, mayTouch)
			}
			c.Set(keyScopeCtxKey, e.scope)
			c.Request().Header.Set("X-Actor", e.actor)
			if e.space != "" {
				c.Request().Header.Set("X-Space", e.space)
			}
			return next(c)
		}
	}
}

func apiTracingMiddleware(em tracing.Emitter) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			req := c.Request()
			p := req.URL.Path
			if p == "/health" || p == "/healthz" || p == "/readyz" || p == "/metrics" {
				return next(c)
			}

			ctx := tracing.Start(req.Context(), "api", req.Method+" "+p)
			if q := c.QueryParam("q"); q != "" {
				tracing.SetQuery(ctx, q)
			}
			c.SetRequest(req.WithContext(ctx))

			err := next(c)

			rec := tracing.Finish(ctx, err)
			if rec != nil {
				em.Emit(*rec)
			}
			return err
		}
	}
}

func oidcMiddleware(verifier *oidc.IDTokenVerifier) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			auth := c.Request().Header.Get("Authorization")
			raw, ok := strings.CutPrefix(auth, "Bearer ")
			if !ok || raw == "" {
				return echo.NewHTTPError(http.StatusUnauthorized, "missing bearer token")
			}
			token, err := verifier.Verify(c.Request().Context(), raw)
			if err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid token")
			}
			var claims struct {
				Email string `json:"email"`
				Sub   string `json:"sub"`
			}
			if err := token.Claims(&claims); err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid claims")
			}
			actor := claims.Email
			if actor == "" {
				actor = claims.Sub
			}
			c.Request().Header.Set("X-Actor", actor)
			return next(c)
		}
	}
}
