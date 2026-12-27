package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/kiwifs/kiwifs/internal/api"
	"github.com/kiwifs/kiwifs/internal/backup"
	"github.com/kiwifs/kiwifs/internal/bootstrap"
	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/docexport"
	"github.com/kiwifs/kiwifs/internal/lockdir"
	"github.com/kiwifs/kiwifs/internal/mcpserver"
	kiwinfs "github.com/kiwifs/kiwifs/internal/nfs"
	"github.com/kiwifs/kiwifs/internal/protoauth"
	kiwis3 "github.com/kiwifs/kiwifs/internal/s3"
	"github.com/kiwifs/kiwifs/internal/spaces"
	"github.com/kiwifs/kiwifs/internal/watcher"
	kiwidav "github.com/kiwifs/kiwifs/internal/webdav"
	"github.com/spf13/cobra"
	nfs "github.com/willscott/go-nfs"
	"golang.org/x/sync/errgroup"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the KiwiFS server",
	Example: `  kiwifs serve --root ~/my-knowledge --port 3333
  kiwifs serve --root /data/knowledge --port 3333 --host 0.0.0.0`,
	RunE: runServe,
}

func init() {
	serveCmd.Flags().StringP("root", "r", "./knowledge", "knowledge root directory")
	serveCmd.Flags().IntP("port", "p", 3333, "HTTP port")
	serveCmd.Flags().String("host", "0.0.0.0", "bind address")
	serveCmd.Flags().String("search", "sqlite", "search engine: sqlite | grep")
	serveCmd.Flags().String("versioning", "git", "versioning strategy: git | cow | none")
	serveCmd.Flags().String("auth", "none", "auth type: none | apikey | perspace | oidc")
	serveCmd.Flags().String("api-key", "", "API key (required if auth=apikey)")
	serveCmd.Flags().String("oidc-issuer", "", "OIDC provider issuer URL (required if auth=oidc)")
	serveCmd.Flags().String("oidc-client-id", "", "OIDC client ID (required if auth=oidc)")
	serveCmd.Flags().Bool("async-commit", true, "enable async batched git commits (default true)")
	serveCmd.Flags().Int("batch-window", 200, "async commit batch window in milliseconds")
	serveCmd.Flags().Int("batch-max-size", 50, "max paths per async commit batch")
	serveCmd.Flags().Bool("no-watch", false, "disable the fsnotify watcher that catches direct writes to --root")
	serveCmd.Flags().Bool("webdav", false, "enable the WebDAV server alongside the REST API")
	serveCmd.Flags().Int("webdav-port", 3335, "WebDAV listen port (used when --webdav is set)")
	serveCmd.Flags().Bool("nfs", false, "enable the NFS server (userspace NFSv3 for Docker/K8s native mounts)")
	serveCmd.Flags().Int("nfs-port", 2049, "NFS listen port (used when --nfs is set)")
	serveCmd.Flags().String("nfs-allow", "", "comma-separated CIDRs allowed to mount NFS (default: localhost only)")
	serveCmd.Flags().Bool("s3", false, "enable the S3-compatible API (aws cli, boto3, rclone)")
	serveCmd.Flags().Int("s3-port", 3334, "S3 API listen port (used when --s3 is set)")
	serveCmd.Flags().StringSlice("space", nil, "register an additional space (repeatable, format: name=path). Enables multi-space routing at /api/kiwi/{name}/...")
}

func serveProtocolProbe(name string, enabled bool, host string, port int) api.ProtocolHealthProbe {
	if !enabled {
		return api.ProtocolHealthProbe{Name: name, Enabled: false}
	}
	probeHost := host
	if probeHost == "" || probeHost == "0.0.0.0" || probeHost == "::" || probeHost == "[::]" {
		probeHost = "127.0.0.1"
	}
	addr := net.JoinHostPort(probeHost, fmt.Sprint(port))
	return api.NewTCPProtocolHealthProbe(name, true, addr, port, 250*time.Millisecond)
}

func runServe(cmd *cobra.Command, args []string) error {
	root, _ := cmd.Flags().GetString("root")

	// Exclusive flock: prevent two servers from sharing the same data dir.
	// Uses flock(2) on POSIX — the kernel releases it on any form of exit
	// (including SIGKILL), so there's no stale-lock problem.
	dirLock, err := lockdir.Acquire(root)
	if err != nil {
		return err
	}
	defer dirLock.Release()

	// Auto-init: if root has no .kiwi/config.toml, initialize it.
	kiwiConfig := fmt.Sprintf("%s/.kiwi/config.toml", root)
	if _, err := os.Stat(kiwiConfig); os.IsNotExist(err) {
		log.Printf("No config found at %s — auto-initializing...", root)
		initCmd.Flags().Set("root", root)
		if err := runInit(initCmd, nil); err != nil {
			return fmt.Errorf("auto-init: %w", err)
		}
	}

	// Load TOML config as base; CLI flags that were explicitly set override it.
	cfg, err := config.Load(root)
	if err != nil {
		log.Printf("warning: could not load config.toml (%v) — using defaults", err)
		cfg = &config.Config{}
	}

	applyFlag := func(name string, apply func()) {
		if cmd.Flags().Changed(name) {
			apply()
		}
	}

	applyFlag("port", func() { cfg.Server.Port, _ = cmd.Flags().GetInt("port") })
	applyFlag("host", func() { cfg.Server.Host, _ = cmd.Flags().GetString("host") })
	applyFlag("search", func() { cfg.Search.Engine, _ = cmd.Flags().GetString("search") })
	applyFlag("versioning", func() { cfg.Versioning.Strategy, _ = cmd.Flags().GetString("versioning") })
	applyFlag("async-commit", func() {
		v, _ := cmd.Flags().GetBool("async-commit")
		cfg.Versioning.AsyncCommit = &v
	})
	applyFlag("batch-window", func() { cfg.Versioning.BatchWindowMs, _ = cmd.Flags().GetInt("batch-window") })
	applyFlag("batch-max-size", func() { cfg.Versioning.BatchMaxSize, _ = cmd.Flags().GetInt("batch-max-size") })
	applyAuthFlags(cmd, cfg)

	// Apply flag defaults for fields still unset after TOML load.
	if cfg.Server.Port == 0 {
		cfg.Server.Port, _ = cmd.Flags().GetInt("port")
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host, _ = cmd.Flags().GetString("host")
	}
	if cfg.Search.Engine == "" {
		cfg.Search.Engine, _ = cmd.Flags().GetString("search")
	}
	if cfg.Versioning.Strategy == "" {
		cfg.Versioning.Strategy, _ = cmd.Flags().GetString("versioning")
	}
	cfg.Storage.Root = root

	noWatch, _ := cmd.Flags().GetBool("no-watch")

	// In multi-space mode, filter API keys so each space's server only
	// accepts keys scoped to that space. Applied before building the
	// default stack so its auth middleware is correctly configured.
	spaceSpecs, _ := cmd.Flags().GetStringSlice("space")
	primaryName := cfg.PrimarySpaceName()
	multiSpace := len(spaceSpecs) > 0 || len(cfg.Spaces) > 0
	primaryAuth := func(c *config.Config) config.AuthConfig {
		if multiSpace {
			return spaces.FilterKeysForSpace(c, primaryName).Auth
		}
		return c.Auth
	}
	defaultCfg := cfg
	if multiSpace {
		defaultCfg = spaces.FilterKeysForSpace(cfg, primaryName)
	}
	stack, err := bootstrap.Build(primaryName, root, defaultCfg)
	if err != nil {
		return err
	}
	defer stack.Close()

	if err := wireMCPHTTP(stack); err != nil {
		return err
	}

	// Log availability of external document export tools (Pandoc, Marp,
	// MkDocs, etc.) so operators know which export formats are usable.
	docexport.LogDeps("")

	// Recover any paths that were written to disk but not committed
	// before a previous crash. Must run before the watcher starts so
	// the git audit trail has no silent gaps.
	stack.Pipeline.DrainUncommitted(context.Background())

	if !noWatch {
		w, werr := watcher.New(root, stack.Store, stack.Pipeline)
		if werr != nil {
			log.Printf("warning: fsnotify watcher unavailable (%v) — running without it", werr)
		} else {
			w.Start()
			defer w.Close()
			log.Printf("fsnotify watcher: watching %s for direct .md writes", root)
		}
	}

	if cfg.Backup.Remote != "" {
		syncer, berr := backup.New(root, cfg.Backup.Remote, cfg.Backup.Branch, cfg.Backup.Interval, cfg.Backup.IsRebaseBeforePush())
		if berr != nil {
			log.Printf("warning: backup sync disabled (%v)", berr)
		} else {
			stack.Server.SetBackupStatus(func() any { return syncer.Status() })
			syncer.Start()
			defer syncer.Close()
		}
	}

	wantWebDAV, _ := cmd.Flags().GetBool("webdav")
	webdavPort, _ := cmd.Flags().GetInt("webdav-port")
	wantNFS, _ := cmd.Flags().GetBool("nfs")
	nfsPort, _ := cmd.Flags().GetInt("nfs-port")
	wantS3, _ := cmd.Flags().GetBool("s3")
	s3Port, _ := cmd.Flags().GetInt("s3-port")

	// S3 and WebDAV expose the whole tree, so they must enforce the same
	// [auth] as REST or refuse to start; serving them open would bypass it.
	var protoAuths []protoAuthBinding
	protocolAuth := func(label string, authFor func(*config.Config) config.AuthConfig) (*protoauth.Checker, error) {
		auth := authFor(cfg)
		c, err := protoauth.New(auth)
		if err != nil {
			return nil, fmt.Errorf("%s: %w — disable it or use auth.type = \"apikey\" or \"perspace\"", label, err)
		}
		if c.IsOpen() {
			log.Printf("WARNING: %s accepts unauthenticated reads and writes (auth.type=%q)", label, auth.Type)
		}
		protoAuths = append(protoAuths, protoAuthBinding{label: label, authFor: authFor, checker: c})
		return c, nil
	}
	var davAuth, s3Auth *protoauth.Checker
	if wantWebDAV {
		if davAuth, err = protocolAuth("WebDAV", primaryAuth); err != nil {
			return err
		}
	}
	if wantS3 && len(spaceSpecs) == 0 {
		if s3Auth, err = protocolAuth("S3 API", primaryAuth); err != nil {
			return err
		}
	}

	stack.Server.SetProtocolHealth([]api.ProtocolHealthProbe{
		serveProtocolProbe("s3", wantS3, cfg.Server.Host, s3Port),
		serveProtocolProbe("webdav", wantWebDAV, cfg.Server.Host, webdavPort),
		serveProtocolProbe("nfs", wantNFS, cfg.Server.Host, nfsPort),
	})

	// Root context wired to SIGINT / SIGTERM. All servers derive from this,
	// so a single Ctrl-C fans out shutdown across REST, WebDAV, NFS, and S3
	// instead of leaving any of them half-serving during process exit.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	g, gctx := errgroup.WithContext(ctx)

	const shutdownTimeout = 15 * time.Second

	// runHTTP wires an http.Server under the errgroup so every alt-protocol
	// HTTP endpoint drains on shutdown signal with the same policy. label
	// only exists for logging.
	runHTTP := func(label string, srv *http.Server) {
		g.Go(func() error {
			log.Printf("%s listening on http://%s", label, srv.Addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				return fmt.Errorf("%s: %w", label, err)
			}
			return nil
		})
		g.Go(func() error {
			<-gctx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
			defer cancel()
			_ = srv.Shutdown(shutCtx)
			return nil
		})
	}

	if wantWebDAV {
		addr := fmt.Sprintf("%s:%d", cfg.Server.Host, webdavPort)
		handler := kiwidav.New(root, stack.Pipeline, "webdav", davAuth).Handler("")
		runHTTP("KiwiFS WebDAV", &http.Server{Addr: addr, Handler: handler})
	}

	if wantNFS {
		allowSpec, _ := cmd.Flags().GetString("nfs-allow")
		allow, aerr := kiwinfs.ParseAllow(allowSpec)
		if aerr != nil {
			return fmt.Errorf("parse --nfs-allow: %w", aerr)
		}
		nfsSrv, nerr := kiwinfs.New(root, stack.Pipeline, allow)
		if nerr != nil {
			log.Printf("warning: NFS server init failed (%v) — skipping NFS", nerr)
		} else {
			addr := fmt.Sprintf("%s:%d", cfg.Server.Host, nfsPort)
			listener, nerr := net.Listen("tcp", addr)
			if nerr != nil {
				log.Printf("warning: NFS listener failed (%v) — skipping NFS", nerr)
			} else {
				handler := nfsSrv.Handler()
				g.Go(func() error {
					log.Printf("KiwiFS NFS listening on nfs://%s", addr)
					log.Printf("  Docker: docker run --mount type=nfs,source=/,target=/mnt/kiwi,o=addr=%s ...", cfg.Server.Host)
					log.Printf("  macOS:  mount -t nfs %s:/ /mnt/kiwi", cfg.Server.Host)
					err := nfs.Serve(listener, handler)
					// go-nfs returns an error when the listener closes;
					// treat that as a clean shutdown rather than a fatal
					// signal that would take the whole process down.
					if err != nil && !errors.Is(err, net.ErrClosed) {
						return fmt.Errorf("nfs: %w", err)
					}
					return nil
				})
				g.Go(func() error {
					<-gctx.Done()
					// go-nfs has no Shutdown — closing the listener is the
					// only way to stop nfs.Serve from accepting new conns.
					_ = listener.Close()
					return nil
				})
			}
		}
	}

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)

	// Always create a Manager so /api/spaces is available even in
	// single-space mode. The default space is registered first (fallback
	// for non-prefixed requests) so existing clients keep working.
	spaceMgr := spaces.NewManager(cfg)
	spaceMgr.OnStackCreated = func(s *bootstrap.Stack) {
		mcpSrv, _, err := mcpserver.New(mcpserver.Options{
			Backend: mcpserver.NewStackBackend(s),
			Emitter: s.Emitter,
		})
		if err != nil {
			log.Printf("mcp init for space: %v", err)
			return
		}
		s.Server.SetMCPHandler(mcpserver.StreamableHTTPHandler(mcpSrv))
	}
	if err := spaceMgr.RegisterStack(primaryName, root, stack); err != nil {
		return fmt.Errorf("register %q space: %w", primaryName, err)
	}
	if primaryName != "default" {
		log.Printf("space %q mounted at /api/kiwi/%s → %s (primary)", primaryName, primaryName, root)
	}
	// Register spaces from --space CLI flags.
	for _, spec := range spaceSpecs {
		name, spacePath, ok := strings.Cut(spec, "=")
		name = strings.TrimSpace(name)
		spacePath = strings.TrimSpace(spacePath)
		if !ok || name == "" || spacePath == "" {
			return fmt.Errorf("invalid --space %q (want name=path)", spec)
		}
		spacePath = spaces.ResolveRoot(root, spacePath)
		sub := spaces.SubConfig(cfg, spacePath, nil)
		filtered := spaces.FilterKeysForSpace(sub, name)
		if err := spaceMgr.AddSpace(name, spacePath, filtered); err != nil {
			return fmt.Errorf("add space %q: %w", name, err)
		}
		log.Printf("space %q mounted at /api/kiwi/%s → %s", name, name, spacePath)
	}

	// Register spaces from [[spaces]] in config.toml. Entries that
	// duplicate a --space flag are silently skipped so operators can
	// migrate from CLI to config without a conflict on restart.
	for _, sc := range cfg.Spaces {
		if sc.Name == "" || sc.Root == "" {
			log.Printf("warning: ignoring spaces entry with empty name or root")
			continue
		}
		if _, exists := spaceMgr.GetSpace(sc.Name); exists {
			continue
		}
		spacePath := spaces.ResolveRoot(root, sc.Root)
		sub := spaces.SubConfig(cfg, spacePath, sc.Backup)
		filtered := spaces.FilterKeysForSpace(sub, sc.Name)
		if err := spaceMgr.AddSpace(sc.Name, spacePath, filtered); err != nil {
			return fmt.Errorf("add config space %q: %w", sc.Name, err)
		}
		log.Printf("space %q mounted at /api/kiwi/%s → %s (from config.toml)", sc.Name, sc.Name, spacePath)
	}

	// Restore dynamically created spaces that were persisted to
	// .kiwi/spaces.json by previous CreateSpace calls.
	if n := spaceMgr.LoadDynamic(); n > 0 {
		log.Printf("restored %d space(s) from spaces.json", n)
	}

	defer spaceMgr.Close()
	mgrHandler := spaceMgr.Handler()

	if wantS3 {
		s3Addr := fmt.Sprintf("%s:%d", cfg.Server.Host, s3Port)
		var s3Srv *kiwis3.Server
		if len(spaceSpecs) > 0 {
			// One bucket per space. Order matches Manager.ListSpaces so
			// awscli sees buckets in the same order they were registered.
			buckets := map[string]kiwis3.SpaceBackend{}
			order := spaceMgr.ListSpaces()
			for _, name := range order {
				sp, _ := spaceMgr.GetSpace(name)
				if sp == nil || sp.Stack == nil {
					continue
				}
				bucketAuth, err := protocolAuth(fmt.Sprintf("S3 bucket %q", name), func(c *config.Config) config.AuthConfig {
					return spaces.FilterKeysForSpace(c, name).Auth
				})
				if err != nil {
					return err
				}
				buckets[name] = kiwis3.SpaceBackend{
					Store: sp.Stack.Store,
					Pipe:  sp.Stack.Pipeline,
					Auth:  bucketAuth,
				}
			}
			s3Srv = kiwis3.NewMultiSpace(buckets, order)
			for _, name := range order {
				log.Printf("  aws s3 ls s3://%s/ --endpoint-url http://%s:%d", name, cfg.Server.Host, s3Port)
			}
		} else {
			s3Srv = kiwis3.New(root, stack.Pipeline, stack.Store, s3Auth)
			log.Printf("  aws s3 ls s3://knowledge/ --endpoint-url http://%s:%d", cfg.Server.Host, s3Port)
			log.Printf("  aws s3 cp file.md s3://knowledge/path/ --endpoint-url http://%s:%d", cfg.Server.Host, s3Port)
		}
		runHTTP("KiwiFS S3 API", &http.Server{Addr: s3Addr, Handler: s3Srv.Handler()})
	}

	if len(spaceSpecs) > 0 {
		log.Printf("KiwiFS multi-space serving on http://%s", addr)
	} else {
		log.Printf("KiwiFS serving %s on http://%s", root, addr)
	}
	runHTTP("KiwiFS", &http.Server{Addr: addr, Handler: mgrHandler})

	// SIGHUP → hot-reload auth from disk. Matches how nginx, haproxy, and
	// Postgres reload their key material; operators rotating an API key
	// can now do so without dropping an in-flight upload. We only swap
	// auth config (safe behind an atomic pointer inside api.Server) —
	// port changes / versioner swaps still require a restart because
	// those are structural.
	sighup := make(chan os.Signal, 1)
	signal.Notify(sighup, syscall.SIGHUP)
	g.Go(func() error {
		for {
			select {
			case <-gctx.Done():
				signal.Stop(sighup)
				return nil
			case <-sighup:
				newCfg, err := config.Load(root)
				if err != nil {
					log.Printf("sighup: config reload failed (%v) — keeping old keys", err)
					continue
				}
				applyAuthFlags(cmd, newCfg)
				for _, name := range spaceMgr.ListSpaces() {
					sp, ok := spaceMgr.GetSpace(name)
					if !ok || sp == nil || sp.Server == nil {
						continue
					}
					// Same rule as startup: the primary space follows
					// primaryAuth, every other space the AddSpace filter.
					auth := spaces.FilterKeysForSpace(newCfg, name).Auth
					if name == primaryName {
						auth = primaryAuth(newCfg)
					}
					sp.Server.ReloadAuth(&auth)
				}
				for _, p := range protoAuths {
					if err := p.checker.Reload(p.authFor(newCfg)); err != nil {
						log.Printf("sighup: %s now rejects every request: %v", p.label, err)
					}
				}
				log.Printf("sighup: auth reloaded for %d space(s)", len(spaceMgr.ListSpaces()))
			}
		}
	})

	// Signal-triggered context cancellation propagates through gctx once
	// any server returns an error OR the signal fires. Wait returns the
	// first non-nil error — or nil on a clean shutdown.
	err = g.Wait()
	// A caller-triggered signal produces ctx.Err() == context.Canceled;
	// don't treat that as a runtime failure.
	if err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	log.Printf("shutdown complete")
	return nil
}

func wireMCPHTTP(stack *bootstrap.Stack) error {
	mcpSrv, _, err := mcpserver.New(mcpserver.Options{
		Backend: mcpserver.NewStackBackend(stack),
		Emitter: stack.Emitter,
	})
	if err != nil {
		return fmt.Errorf("mcp init: %w", err)
	}
	stack.Server.SetMCPHandler(mcpserver.StreamableHTTPHandler(mcpSrv))
	return nil
}

// protoAuthBinding ties a protocol server's credential checker to the
// slice of [auth] it enforces, so SIGHUP reloads rotate its keys too.
// applyAuthFlags layers the auth command-line flags over a loaded config.
// SIGHUP reloads go through it too; a reload that dropped --auth would come
// back with no auth type, which serves every request without a login.
func applyAuthFlags(cmd *cobra.Command, cfg *config.Config) {
	flags := cmd.Flags()
	if flags.Changed("auth") {
		cfg.Auth.Type, _ = flags.GetString("auth")
	}
	if flags.Changed("api-key") {
		cfg.Auth.APIKey, _ = flags.GetString("api-key")
	}
	if flags.Changed("oidc-issuer") {
		cfg.Auth.OIDC.Issuer, _ = flags.GetString("oidc-issuer")
	}
	if flags.Changed("oidc-client-id") {
		cfg.Auth.OIDC.ClientID, _ = flags.GetString("oidc-client-id")
	}
	if cfg.Auth.Type == "" {
		cfg.Auth.Type, _ = flags.GetString("auth")
	}
}

type protoAuthBinding struct {
	label   string
	authFor func(*config.Config) config.AuthConfig
	checker *protoauth.Checker
}
