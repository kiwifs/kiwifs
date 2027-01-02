package links

import (
	"context"
	"sort"
	"strings"

	"github.com/kiwifs/kiwifs/internal/storage"
)

// Space is a read-only view of one space for a single reader. Permission
// predicates belong to a request, never to the shared resolver or graph cache.
type Space struct {
	Name   string
	Store  storage.Storage
	Linker interface {
		Backlinks(context.Context, string) ([]Entry, error)
	}
	Resolver  *Resolver
	PublicURL string
	Allow     func(path string) bool
}

// View looks up registered spaces at read time. An empty path asks for
// backlink discovery, which is distinct from a direct unlisted page read.
type View struct {
	Space
	Names  func() []string
	Lookup func(name, path string) (Space, bool)
}

func (s Space) allows(path string) bool { return s.Allow == nil || s.Allow(path) }

func (s Space) exists(ctx context.Context, path string) bool {
	if !s.allows(path) || s.Store == nil {
		return false
	}
	entry, err := s.Store.Stat(ctx, path)
	return err == nil && !entry.IsDir
}

// Target performs no basename, suffix, or relative resolution. Missing
// and denied pages both return the zero view and false.
func (v View) Target(ctx context.Context, t WikiTarget) (View, bool) {
	if v.Lookup == nil || t.Space == "" {
		return View{}, false
	}
	path := t.MarkdownPath()
	dst, ok := v.Lookup(t.Space, path)
	if !ok || !dst.exists(ctx, path) {
		return View{}, false
	}
	v.Space = dst
	return v, true
}

func (v View) Visible(ctx context.Context, t WikiTarget) bool {
	_, ok := v.Target(ctx, t)
	return ok
}

func (v View) Resolve(ctx context.Context, content string) string {
	if v.Resolver == nil {
		return content
	}
	return v.Resolver.ResolveFor(ctx, content, v.PublicURL, v.Allow, func(t WikiTarget) bool { return v.Visible(ctx, t) })
}

// Reference preserves local response strings and qualifies sources in
// other spaces so equal filenames remain distinguishable.
func (e Entry) Reference() string {
	if e.Space == "" {
		return e.Path
	}
	return "space:" + e.Space + "/" + strings.TrimPrefix(e.Path, "/")
}

type spaceLinker interface {
	SpaceBacklinks(ctx context.Context, space, path string) ([]Entry, error)
}

// Backlinks queries each readable index independently. With a scoped key,
// even a matching row is private until its source path passes the check.
func (v View) Backlinks(ctx context.Context, path string) ([]Entry, error) {
	out := []Entry{}
	if !v.allows(path) {
		return out, nil
	}
	// A direct read of an unlisted page does not grant listing rights.
	if v.Lookup != nil {
		current, ok := v.Lookup(v.Name, "")
		if !ok || !current.allows(path) {
			return out, nil
		}
		v.Allow = current.Allow
	}
	if v.Linker != nil {
		rows, err := v.Linker.Backlinks(ctx, path)
		if err != nil {
			return nil, err
		}
		for _, e := range rows {
			if v.allows(e.Path) {
				out = append(out, e)
			}
		}
	}
	path = strings.TrimPrefix(path, "/")
	if v.Names == nil || v.Lookup == nil || !v.exists(ctx, path) {
		return out, nil
	}
	for _, name := range v.Names() {
		src, ok := v.Space, true
		if name != v.Name || src.Linker == nil {
			src, ok = v.Lookup(name, "")
		}
		if !ok {
			continue
		}
		index, ok := src.Linker.(spaceLinker)
		if !ok {
			continue
		}
		rows, err := index.SpaceBacklinks(ctx, v.Name, path)
		if err != nil {
			return nil, err
		}
		for _, e := range rows {
			if !src.allows(e.Path) {
				continue
			}
			if name != v.Name {
				e.Space = name
			}
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Space != b.Space {
			return a.Space < b.Space
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Relation < b.Relation
	})
	// A same-space qualified link and a local link can name the same page.
	merged := out[:0]
	for _, e := range out {
		if n := len(merged); n > 0 && merged[n-1].Space == e.Space && merged[n-1].Path == e.Path && merged[n-1].Relation == e.Relation {
			merged[n-1].Count += e.Count
		} else {
			merged = append(merged, e)
		}
	}
	return merged, nil
}

// Incoming returns the string form used by previews and graph walks.
func (v View) Incoming(ctx context.Context, path string) []string {
	entries, _ := v.Backlinks(ctx, path)
	refs := make([]string, 0, len(entries))
	for _, e := range entries {
		refs = append(refs, e.Reference())
	}
	return refs
}

// VisibleEdges never mutates the cached edges. Leave the raw target intact
// so callers can still recover its original spelling and heading.
func (v View) VisibleEdges(ctx context.Context, edges []Edge) []Edge {
	var out []Edge
	for i, e := range edges {
		t, ok := ParseWikiTarget(e.Target)
		if !ok || t.Space != "" {
			if out == nil {
				out = make([]Edge, i, len(edges))
				copy(out, edges[:i])
			}
			if !ok || !v.Visible(ctx, t) {
				continue
			}
			e.TargetSpace = t.Space
		}
		if out != nil {
			out = append(out, e)
		}
	}
	if out == nil {
		return edges
	}
	return out
}

func (v View) VisibleTargets(ctx context.Context, targets []string) []string {
	out := targets[:0]
	for _, raw := range targets {
		if t, ok := ParseWikiTarget(raw); ok && (t.Space == "" || v.Visible(ctx, t)) {
			out = append(out, raw)
		}
	}
	return out
}

// HasTarget leaves local matching to the caller's existing index. A
// heading without a page points into the current document.
func (v View) HasTarget(ctx context.Context, raw string, local func(string) bool) bool {
	t, ok := ParseWikiTarget(raw)
	if !ok {
		return false
	}
	if t.Space != "" {
		return v.Visible(ctx, t)
	}
	page, _, _ := strings.Cut(LocalWikiTarget(raw), "#")
	page = strings.TrimSpace(page)
	return page == "" || local(strings.ToLower(page))
}
