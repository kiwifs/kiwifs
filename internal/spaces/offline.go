package spaces

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/storage"
)

// OfflineLinks is for commands running as the local filesystem user. Do
// not start servers, initialize indexes or create missing roots during lint.
func OfflineLinks(root string, cfg *config.Config) links.View {
	primary := cfg.PrimarySpaceName()
	roots := map[string]string{primary: root}
	names := []string{primary}
	add := func(name, dir string) {
		if name != "" && dir != "" && roots[name] == "" {
			roots[name] = dir
			names = append(names, name)
		}
	}
	if cfg != nil {
		for _, sc := range cfg.Spaces {
			if sc.Root != "" {
				add(sc.Name, ResolveRoot(root, sc.Root))
			}
		}
	}
	if data, err := os.ReadFile(filepath.Join(root, ".kiwi", "spaces.json")); err == nil {
		var entries []persistedEntry
		if json.Unmarshal(data, &entries) == nil {
			for _, e := range entries {
				add(e.Name, e.Root)
			}
		}
	}
	v := links.View{Space: links.Space{Name: primary}, Names: func() []string { return names }}
	// A view lasts for one command or MCP request. Build a read-only
	// snapshot lazily, and only if the caller asks for backlinks.
	opened := map[string]links.Space{}
	v.Lookup = func(name, path string) (links.Space, bool) {
		if sp, ok := opened[name]; ok {
			return sp, true
		}
		dir, ok := roots[name]
		if !ok {
			return links.Space{}, false
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return links.Space{}, false
		}
		store, err := storage.NewLocal(dir)
		if err != nil {
			return links.Space{}, false
		}
		sp := links.Space{Name: name, Store: store, Linker: &offlineLinks{store: store}}
		if cfg != nil {
			sp.PublicURL = cfg.ResolvedPublicURL()
		}
		sp.Resolver = links.NewResolver(func(ctx context.Context, add func(string)) error {
			return storage.Walk(ctx, store, "/", func(e storage.Entry) error { add(e.Path); return ctx.Err() })
		})
		opened[name] = sp
		return sp, true
	}
	v.Space, _ = v.Lookup(primary, "")
	return v
}

// offlineLinks avoids opening (or changing) another space's SQLite
// database, which may belong to a running server.
type offlineLinks struct {
	store    storage.Storage
	byTarget map[links.WikiTarget][]links.Entry
}

func (idx *offlineLinks) Backlinks(ctx context.Context, path string) ([]links.Entry, error) {
	return idx.SpaceBacklinks(ctx, "", strings.TrimPrefix(path, "/"))
}

func (idx *offlineLinks) SpaceBacklinks(ctx context.Context, space, path string) ([]links.Entry, error) {
	if idx.byTarget == nil {
		var paths []string
		err := storage.Walk(ctx, idx.store, "/", func(e storage.Entry) error { paths = append(paths, e.Path); return ctx.Err() })
		if err != nil {
			return nil, err
		}
		local := links.BuildPathIndex(paths)
		byTarget := make(map[links.WikiTarget][]links.Entry)
		for _, src := range paths {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			data, err := idx.store.Read(ctx, src)
			if err != nil {
				continue
			}
			for _, raw := range links.Unique(links.Extract(data)) {
				t, ok := links.ParseWikiTarget(raw)
				if !ok {
					continue
				}
				if t.Space == "" {
					t.Page = local.ResolveLink(raw, src)
					if t.Page == "" {
						continue
					}
				} else {
					t.Page = t.MarkdownPath()
				}
				t.Heading = ""
				rows := byTarget[t]
				if n := len(rows); n > 0 && rows[n-1].Path == src {
					rows[n-1].Count++
				} else {
					rows = append(rows, links.Entry{Path: src, Count: 1})
				}
				byTarget[t] = rows
			}
		}
		idx.byTarget = byTarget
	}
	return idx.byTarget[links.WikiTarget{Space: space, Page: path}], nil
}
