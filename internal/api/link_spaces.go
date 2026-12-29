package api

import (
	"context"
	"net/http"
	"net/url"
	"path/filepath"

	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/labstack/echo/v4"
)

// LinkSpaces is implemented by the live manager, including dynamically
// registered spaces. Holding its lock across another space's I/O is unsafe.
type LinkSpaces interface {
	ListSpaces() []string
	LinkServer(name string) *Server
}

func (s *Server) SetLinkSpaces(name string, registry LinkSpaces) {
	s.handlers.spaceName = name
	s.handlers.spaces = registry
}

type linkAuthKey struct{}

func withLinkAuth(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		req := c.Request()
		ctx := context.WithValue(req.Context(), linkAuthKey{}, req.Header.Get("Authorization"))
		c.SetRequest(req.WithContext(ctx))
		return next(c)
	}
}

// A link within a key's folder may be a symlink into a different folder.
func (h *Handlers) scopedRead(allow func(string) bool) func(string) bool {
	local, ok := h.store.(*storage.Local)
	if allow == nil || !ok {
		return allow
	}
	return func(path string) bool {
		if !allow(path) {
			return false
		}
		real, err := filepath.EvalSymlinks(local.AbsPath(path))
		if err != nil {
			return false
		}
		rel, err := filepath.Rel(local.AbsPath(""), real)
		return err == nil && filepath.IsLocal(rel) && allow(filepath.ToSlash(rel))
	}
}

func (h *Handlers) linkSpace(allow func(string) bool) links.Space {
	return links.Space{Name: h.spaceName, Store: h.store, Linker: h.linker, Resolver: h.linkResolver, PublicURL: h.publicURL, Allow: h.scopedRead(allow)}
}

// LinkView is shared by MCP and REST. Replay only the caller's credentials
// against the destination's live auth policy, never the source's actor or
// a client-supplied space header. No HTTP request leaves this process.
func (s *Server) LinkView(ctx context.Context) links.View {
	return s.handlers.linkView(ctx, nil)
}

func (h *Handlers) requestLinks(c echo.Context) links.View {
	allow, _ := c.Get(keyPathScopeCtxKey).(func(string) bool)
	ctx := context.WithValue(c.Request().Context(), linkAuthKey{}, c.Request().Header.Get("Authorization"))
	return h.linkView(ctx, allow)
}

func (h *Handlers) linkView(ctx context.Context, allow func(string) bool) links.View {
	view := links.View{Space: h.linkSpace(allow)}
	if h.spaces == nil {
		return view
	}
	view.Names = h.spaces.ListSpaces
	view.Lookup = func(name, path string) (links.Space, bool) {
		dst := h.spaces.LinkServer(name)
		if dst == nil {
			return links.Space{}, false
		}
		route := "/api/kiwi/backlinks"
		if path != "" {
			route = "/api/kiwi/file"
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, route+"?path="+url.QueryEscape(path), nil)
		if token, ok := ctx.Value(linkAuthKey{}).(string); ok {
			req.Header.Set("Authorization", token)
		}
		c := dst.echo.NewContext(req, nil)
		c.SetPath(route)
		var space links.Space
		err := dst.AuthMiddleware()(func(c echo.Context) error {
			scope, _ := c.Get(keyPathScopeCtxKey).(func(string) bool)
			space = dst.handlers.linkSpace(scope)
			return nil
		})(c)
		return space, err == nil && space.Store != nil
	}
	return view
}
