// Package s3 exposes a S3-compatible HTTP API on top of the KiwiFS
// pipeline. The wire format and request routing come from
// github.com/johannesboyne/gofakes3 (battle-tested by rclone, awscli,
// boto3, MinIO clients); the per-request behaviour comes from the
// adapter in this package, which routes writes through the pipeline so
// versioning / search / link / vector / SSE all fan out exactly as they
// would for a REST PUT.
//
// The previous hand-rolled implementation only spoke ListObjectsV1
// without delimiter or pagination — `aws s3 ls --recursive`,
// `aws s3 sync`, and boto3's `list_objects_v2` all failed silently or
// returned partial results. Swapping to the library gets V2 + delimiter
// + continuation tokens for free.
package s3

import (
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/johannesboyne/gofakes3"
	"github.com/kiwifs/kiwifs/internal/pipeline"
	"github.com/kiwifs/kiwifs/internal/protoauth"
	"github.com/kiwifs/kiwifs/internal/storage"
)

// Server is the HTTP-facing S3 endpoint. It composes a gofakes3 server
// (XML framing, request routing, signature parsing) with the local
// adapter (which knows how to read/write through the pipeline) and a
// thin Bearer-token auth layer.
type Server struct {
	handler http.Handler
	auth    map[string]*protoauth.Checker
}

// New wires the gofakes3 server to a Backend serving the default
// single-space bucket "knowledge". auth gates every request; a nil auth
// denies everything.
//
// Use NewMultiSpace when --space entries are configured so each space
// is addressable as its own bucket.
func New(_ string, pipe *pipeline.Pipeline, store storage.Storage, auth *protoauth.Checker) *Server {
	return NewMultiSpace(map[string]SpaceBackend{
		defaultBucket: {Store: store, Pipe: pipe, Auth: auth},
	}, []string{defaultBucket})
}

// NewMultiSpace wires the gofakes3 server with one bucket per space.
// `order` controls the order ListBuckets returns names — it should match
// the registration order from spaces.Manager so the bucket list is
// deterministic across restarts.
func NewMultiSpace(buckets map[string]SpaceBackend, order []string) *Server {
	be := newAdapter(buckets, order)
	g := gofakes3.New(be,
		// AutoBucket spares clients an explicit CreateBucket on first
		// PUT — they treat the single "knowledge" bucket as already
		// existing, which is what they observe via ListBuckets anyway.
		gofakes3.WithAutoBucket(true),
		// We never enforce time skew; an agent on a sandboxed VM may
		// have a wonky clock and we don't care for read/write
		// correctness.
		gofakes3.WithTimeSkewLimit(0),
	)
	auth := make(map[string]*protoauth.Checker, len(buckets))
	for name, b := range buckets {
		auth[name] = b.Auth
	}
	return &Server{handler: g.Server(), auth: auth}
}

// Handler returns the http.Handler suitable for mounting at /s3 (or
// wherever the serve command exposes it). Unless a bucket's auth is
// open, every request must carry `Authorization: Bearer <key>` —
// gofakes3 otherwise speaks unauthenticated S3, which would expose the
// entire knowledge tree to anyone who can reach the port.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		write := r.Method != http.MethodGet && r.Method != http.MethodHead
		bucket, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if !s.allow(bucket, token, write) || !s.allowCopySource(r, token) {
			// gofakes3's response framing is XML; replicate so a denied
			// client sees the same error shape it would for any other
			// failure rather than a free-form text body that breaks
			// SDK parsing.
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>AccessDenied</Code><Message>invalid or missing API key</Message></Error>`)
			return
		}
		s.handler.ServeHTTP(w, r)
	})
}

// allow checks the bucket's own credentials. Requests that name no known
// bucket (ListBuckets, or a typo that should surface as NoSuchBucket)
// pass if the token is good for any bucket.
func (s *Server) allow(bucket, token string, write bool) bool {
	if c, ok := s.auth[bucket]; ok {
		return c.Allow(token, write)
	}
	for _, c := range s.auth {
		if c.Allow(token, write) {
			return true
		}
	}
	return false
}

// allowCopySource authorizes the source of a CopyObject. gofakes3 reads
// the source from whichever bucket X-Amz-Copy-Source names, so a key for
// the destination space alone must not be enough to read another space.
func (s *Server) allowCopySource(r *http.Request, token string) bool {
	for _, src := range r.Header.Values("X-Amz-Copy-Source") {
		raw, _, _ := strings.Cut(strings.TrimPrefix(src, "/"), "/")
		buckets := []string{raw}
		if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != raw {
			buckets = append(buckets, unescaped)
		}
		for _, b := range buckets {
			if !s.allow(b, token, false) {
				return false
			}
		}
	}
	return true
}

// weakETag derives a cheap tag from size+mtime. Suitable for HEAD and
// LIST responses where the full content hash is too expensive to compute
// on every call; GET responses still carry a real MD5 of the body.
func weakETag(size int64, modTime time.Time) string {
	return fmt.Sprintf("%d-%d", size, modTime.UTC().UnixNano())
}

// contentTypeFor picks a reasonable Content-Type based on file extension
// (so .md files render as Markdown in S3 clients that respect the
// header) and falls back to http.DetectContentType on the body when the
// extension isn't recognised.
func contentTypeFor(key string, body []byte) string {
	ext := strings.ToLower(filepath.Ext(key))
	if ext == ".md" || ext == ".markdown" {
		return "text/markdown; charset=utf-8"
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	if len(body) > 0 {
		return http.DetectContentType(body)
	}
	return "application/octet-stream"
}
