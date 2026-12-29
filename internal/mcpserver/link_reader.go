package mcpserver

import (
	"context"
	"os"
	"strings"

	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/pipeline"
	"github.com/kiwifs/kiwifs/internal/spaces"
)

// Only these read tools follow a qualified path. Writers must continue
// to address literal paths in the current space.
type pageReader interface {
	ReadFile(context.Context, string) (string, string, error)
	Backlinks(context.Context, string) ([]Backlink, error)
	Peek(context.Context, string) (*PeekResult, error)
	ResolveWikiLinks(context.Context, string) string
}

func readPageArg(ctx context.Context, b Backend, args map[string]any) (pageReader, string, error) {
	raw, _ := args["path"].(string)
	t, ok := links.ParseWikiTarget(raw)
	if !ok {
		return nil, "", os.ErrNotExist
	}
	if t.Space == "" {
		if strings.HasPrefix(raw, "/space:") {
			raw = strings.TrimPrefix(raw, "/")
			args = map[string]any{"path": raw}
		}
		path, err := readOnlyPathArg(args, "path")
		return b, path, err
	}
	if strings.ContainsAny(t.Space+t.Page, "\r\n\x00") {
		return nil, "", os.ErrNotExist
	}
	switch backend := b.(type) {
	case *LocalBackend:
		if err := backend.init(); err != nil {
			return nil, "", err
		}
		view, found := backend.linkView(ctx).Target(ctx, t)
		if found {
			return localPage{view}, t.MarkdownPath(), nil
		}
	case *RemoteBackend:
		// Header dispatch fails closed on unknown names. Path dispatch could
		// instead fall back to an endpoint in the primary space.
		remote := *backend
		remote.apiPrefix = "/api/kiwi"
		remote.targetSpace = t.Space
		return &remote, t.MarkdownPath(), nil
	}
	return nil, "", os.ErrNotExist
}

func (b *LocalBackend) linkView(ctx context.Context) links.View {
	if !b.ownStack && b.stack.Server != nil {
		return b.stack.Server.LinkView(ctx)
	}
	v := spaces.OfflineLinks(b.root, b.stack.Config)
	v.Store = b.stack.Store
	v.Linker = b.stack.Linker
	v.Resolver = b.stack.LinkResolver
	v.PublicURL = b.PublicURL()
	return v
}

type localPage struct{ view links.View }

func (p localPage) ReadFile(ctx context.Context, path string) (string, string, error) {
	data, err := p.view.Store.Read(ctx, path)
	if err != nil {
		return "", "", os.ErrNotExist
	}
	return string(data), pipeline.ETag(data), nil
}

func (p localPage) ResolveWikiLinks(ctx context.Context, content string) string {
	return p.view.Resolve(ctx, content)
}
