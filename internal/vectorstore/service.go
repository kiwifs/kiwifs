package vectorstore

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/kiwifs/kiwifs/internal/embed"
	"github.com/kiwifs/kiwifs/internal/markdown"
	"github.com/kiwifs/kiwifs/internal/storage"
)

// Service is the high-level semantic-search entry point: it chunks incoming
// text, embeds each chunk with the configured Embedder, writes the vectors
// into the Store, and answers queries by embedding the query and asking the
// Store for the nearest chunks.
//
// API handlers and the fsnotify watcher call Enqueue/EnqueueDelete on the
// hot request path; the embedding call is slow enough (network hop) that
// indexing is pushed onto a background worker pool.
type Service struct {
	root     string
	source   storage.Storage // reindex source; keeps the vectorstore layer storage-agnostic
	embedder embed.Embedder
	store    Store

	chunkSize    int
	chunkOverlap int
	workerCount  int
	chunkContext *contextBuilder

	queue  chan job
	wg     sync.WaitGroup
	stopCh chan struct{}

	// skip is the "this upsert was rolled back before the worker got to it"
	// set. BulkWrite records a path here when it rolls back; the worker
	// LoadAndDelete's before embedding so stale content never reaches the
	// store. AfterFunc prunes entries so an unprocessed skip doesn't linger
	// forever (e.g. if the path is never touched again).
	skip sync.Map // map[string]struct{}
}

// defaultWorkerCount is the number of parallel embedders. Most providers
// tolerate 5 concurrent connections from one client without rate limiting
// (OpenAI, Cohere, Ollama, Vertex all sit above that); picking 5 gets most
// of the parallelism benefit without threatening the provider's defaults.
const defaultWorkerCount = 5

// skipTTL bounds how long a BulkWrite rollback's skip marker is kept. The
// worker normally consumes the queue within a second or two; a full minute
// is generous for extremely slow embedders and still short enough to keep
// the sync.Map bounded under sustained rollbacks.
const skipTTL = 60 * time.Second

type job struct {
	kind    string // "upsert" | "delete"
	path    string
	content []byte
}

// Options tunes the Service. Zero values fall back to sane defaults.
type Options struct {
	ChunkSize    int
	ChunkOverlap int
	QueueSize    int
	// WorkerCount is the number of parallel embed+upsert goroutines. 0
	// falls back to defaultWorkerCount; embedding providers are network-
	// bound and easily handle 5× concurrency, which turns a serial 500ms
	// per chunk into a ~100ms tail for a burst of writes.
	WorkerCount int
	// ContextTemplate is the per-chunk context prefix template. Empty uses
	// DefaultContextTemplate. Compiled by NewService so a malformed template
	// is a startup error, not a per-file log line at index time.
	ContextTemplate string
	// ContextHookURL optionally overrides the template per chunk over HTTP.
	ContextHookURL string
}

// ErrDisabled is returned by endpoints that need a Service when none was
// configured. Callers translate this into a 503 at the HTTP boundary.
var ErrDisabled = errors.New("semantic search is not enabled")

// NewService wires an Embedder to a Store. Both dependencies must be
// non-nil; callers check config.Enabled before constructing. source is
// used only by Reindex to walk the knowledge base — passing nil keeps the
// indexer active but disables reindexing (useful for tests with inline
// Enqueue calls).
//
// Returns an error only for a malformed Options.ContextTemplate: it is
// compiled here so a typo surfaces at startup instead of silently stripping
// context from every chunk indexed thereafter.
func NewService(root string, source storage.Storage, embedder embed.Embedder, store Store, opts Options) (*Service, error) {
	if opts.ChunkSize <= 0 {
		opts.ChunkSize = 1500
	}
	if opts.ChunkOverlap < 0 {
		opts.ChunkOverlap = 150
	}
	if opts.ChunkOverlap >= opts.ChunkSize {
		opts.ChunkOverlap = opts.ChunkSize / 10
	}
	if opts.QueueSize <= 0 {
		opts.QueueSize = 256
	}
	if opts.WorkerCount <= 0 {
		opts.WorkerCount = defaultWorkerCount
	}
	builder, err := newContextBuilder(opts.ContextTemplate, opts.ContextHookURL)
	if err != nil {
		return nil, err
	}
	s := &Service{
		root:         root,
		source:       source,
		embedder:     embedder,
		store:        store,
		chunkSize:    opts.ChunkSize,
		chunkOverlap: opts.ChunkOverlap,
		workerCount:  opts.WorkerCount,
		chunkContext: builder,
		queue:        make(chan job, opts.QueueSize),
		stopCh:       make(chan struct{}),
	}
	for i := 0; i < s.workerCount; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	activateEmbedMetrics()
	return s, nil
}

// Close flushes pending work and releases resources. After the worker
// goroutine exits we drain whatever was still sitting in the queue so a
// shutdown that races with an in-flight Enqueue doesn't silently drop an
// embedding job — a dropped upsert would leave the vector index stale
// until the next reindex.
func (s *Service) Close() error {
	select {
	case <-s.stopCh:
		// already closed
	default:
		close(s.stopCh)
	}
	s.wg.Wait()
	for {
		select {
		case j := <-s.queue:
			s.run(j)
		default:
			return s.store.Close()
		}
	}
}

// Enqueue schedules an async upsert for (path, content). Safe to call from
// hot request paths — drops onto a buffered channel and returns immediately.
// When the queue is full, the new job is dropped with a log line; reindex
// recovers anything lost this way.
func (s *Service) Enqueue(path string, content []byte) {
	if s == nil {
		return
	}
	s.submit(job{kind: "upsert", path: path, content: append([]byte(nil), content...)})
}

// EnqueueDelete schedules an async removal for path.
func (s *Service) EnqueueDelete(path string) {
	if s == nil {
		return
	}
	s.submit(job{kind: "delete", path: path})
}

func (s *Service) submit(j job) {
	select {
	case s.queue <- j:
	default:
		log.Printf("vectorstore: queue full, dropping %s %s", j.kind, j.path)
	}
}

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		select {
		case <-s.stopCh:
			return
		case j := <-s.queue:
			s.run(j)
		}
	}
}

func (s *Service) run(j job) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	switch j.kind {
	case "upsert":
		// BulkWrite rollback path: a failed bulk commit restores the
		// on-disk content but can't rescind an already-queued embed job.
		// The skip set lets the rollback say "don't embed this" after the
		// fact so the vector index isn't seeded from the aborted version.
		if _, skipped := s.skip.LoadAndDelete(j.path); skipped {
			return
		}
		if err := s.Index(ctx, j.path, j.content); err != nil {
			log.Printf("vectorstore: index %s: %v", j.path, err)
		}
	case "delete":
		if err := s.store.RemoveByPath(ctx, j.path); err != nil {
			log.Printf("vectorstore: remove %s: %v", j.path, err)
		}
	}
}

// SkipPath tells the worker pool to discard any upsert job currently queued
// for path. Used by the pipeline's BulkWrite rollback: by the time the
// commit fails and rollback runs, the upsert may already be in the queue
// with the soon-to-be-aborted content, so a plain "restore on disk" isn't
// enough — the vector index would otherwise embed the bad version.
// A TTL'd auto-clear keeps the set bounded if the worker never processes
// the matching job (e.g. Close races, or the path is deleted instead).
func (s *Service) SkipPath(path string) {
	if s == nil {
		return
	}
	s.skip.Store(path, struct{}{})
	time.AfterFunc(skipTTL, func() { s.skip.Delete(path) })
}

// Index embeds content and upserts its chunks. Safe to call concurrently;
// the embedding call may block on the network. Empty files clear any stale
// rows and return nil.
func (s *Service) Index(ctx context.Context, path string, content []byte) error {
	if !storage.IsKnowledgeFile(path) {
		return nil
	}
	var parts []string
	if isMarkdown(path) {
		// Frontmatter is stripped before chunking. Left in, goldmark reads
		// the closing `---` as a setext underline, which turns the last
		// metadata line into a heading and emits the whole YAML block as its
		// own embedded chunk. Page metadata reaches the embedding through the
		// context template instead, where it belongs.
		// Widget fences become their captions and step notes: embedding a
		// body of `activeIndices` keys buys nothing and dilutes the chunk.
		body := markdown.RedactQuiz(markdown.IndexableContent(markdown.BodyAfterFrontmatter(content)))
		fm, err := markdown.Frontmatter(content)
		if err != nil {
			fm = nil
		}
		parts = chunkMarkdownWithContext(body, s.chunkSize, defaultMinChunkSize, &docContext{
			ctx:         ctx,
			path:        path,
			title:       pageTitle(fm, body, path),
			frontmatter: fm,
			builder:     s.chunkContext,
		})
	} else {
		parts = chunk(string(content), s.chunkSize, s.chunkOverlap)
	}
	if len(parts) == 0 {
		return s.store.RemoveByPath(ctx, path)
	}
	vectors, err := embedDocuments(ctx, s.embedder, parts)
	if err != nil {
		return fmt.Errorf("embed: %w", err)
	}
	if len(vectors) != len(parts) {
		return fmt.Errorf("embedder returned %d vectors for %d inputs", len(vectors), len(parts))
	}
	chunks := make([]Chunk, len(parts))
	for i, p := range parts {
		chunks[i] = Chunk{
			ID:       fmt.Sprintf("%s#%d", path, i),
			Path:     path,
			ChunkIdx: i,
			Text:     p,
			Vector:   vectors[i],
		}
	}
	// Remove first, then upsert: if the file shrank, any higher chunk IDs
	// left behind from the previous version are cleared out.
	if err := s.store.RemoveByPath(ctx, path); err != nil {
		return fmt.Errorf("remove stale: %w", err)
	}
	return s.store.Upsert(ctx, chunks)
}

// Search embeds the query and runs a top-k nearest-neighbour search.
func (s *Service) Search(ctx context.Context, query string, topK int) ([]Result, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	if topK <= 0 {
		topK = DefaultTopK
	}
	vec, err := embedQuery(ctx, s.embedder, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}
	return s.store.Search(ctx, vec, topK)
}

// maxFilteredFetch caps how far SearchFiltered widens its fetch before giving
// up on filling topK. A query whose top 4096 chunks are all excluded is not
// going to be rescued by asking for more.
const maxFilteredFetch = 4096

// SearchFiltered runs a nearest-neighbour search, drops results the caller
// rejects, collapses the surviving chunks to one row per path (best chunk
// wins), and returns the top topK paths.
//
// The filter is applied by widening the underlying fetch until topK survivors
// exist or the index is exhausted — not by trimming a topK list after the
// fact, which would return short lists. Store is a narrow interface with a
// dozen implementations, so filtering lives here rather than in each backend.
func (s *Service) SearchFiltered(ctx context.Context, query string, topK int, keep func(path string) bool) ([]Result, error) {
	if strings.TrimSpace(query) == "" {
		return nil, nil
	}
	if topK <= 0 {
		topK = DefaultTopK
	}
	vec, err := embedQuery(ctx, s.embedder, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	fetch := topK
	for {
		raw, err := s.store.Search(ctx, vec, fetch)
		if err != nil {
			return nil, err
		}
		out := DedupeByPath(raw, keep, topK)
		if len(out) >= topK || len(raw) < fetch || fetch >= maxFilteredFetch {
			return out, nil
		}
		fetch *= 4
		if fetch > maxFilteredFetch {
			fetch = maxFilteredFetch
		}
	}
}

// DedupeByPath collapses per-chunk results to one row per path, keeping the
// highest-scoring chunk, and truncates to limit. Input must already be sorted
// best-first, which every Store.Search returns. keep may be nil.
//
// Vector results are per-chunk while FTS results are per-document; anything
// that compares or fuses the two has to reconcile that first.
func DedupeByPath(results []Result, keep func(path string) bool, limit int) []Result {
	out := make([]Result, 0, len(results))
	seen := make(map[string]bool, len(results))
	for _, r := range results {
		if seen[r.Path] {
			continue
		}
		if keep != nil && !keep(r.Path) {
			continue
		}
		seen[r.Path] = true
		out = append(out, r)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out
}

// documentEmbedder lets providers such as E5-style ONNX models distinguish
// indexed passages from search queries while keeping the public Embedder
// interface backward compatible for existing providers.
type documentEmbedder interface {
	EmbedDocuments(ctx context.Context, texts []string) ([][]float32, error)
}

type queryEmbedder interface {
	EmbedQuery(ctx context.Context, text string) ([]float32, error)
}

func embedDocuments(ctx context.Context, e embed.Embedder, texts []string) (vecs [][]float32, err error) {
	ctx, done := meterEmbed(ctx, purposeDocument, texts)
	defer func() { done(err) }()
	if de, ok := e.(documentEmbedder); ok {
		return de.EmbedDocuments(ctx, texts)
	}
	return e.Embed(ctx, texts)
}

func embedQuery(ctx context.Context, e embed.Embedder, text string) (vec []float32, err error) {
	ctx, done := meterEmbed(ctx, purposeQuery, []string{text})
	defer func() { done(err) }()
	if qe, ok := e.(queryEmbedder); ok {
		return qe.EmbedQuery(ctx, text)
	}
	vecs, err := e.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("embedder returned %d vectors for 1 input", len(vecs))
	}
	return vecs[0], nil
}

// Reindex walks the knowledge root and re-embeds every indexable file.
// Returns the number of files processed. Walks via the Storage abstraction
// so non-local backends (future S3-backed or network-FS storage) don't
// need their own reindex code path.
func (s *Service) Reindex(ctx context.Context) (int, error) {
	if s.source == nil {
		return 0, fmt.Errorf("reindex source storage is not configured")
	}
	if err := s.store.Reset(ctx); err != nil {
		return 0, fmt.Errorf("reset store: %w", err)
	}
	count := 0
	walkErr := storage.Walk(ctx, s.source, "/", func(e storage.Entry) error {
		content, err := s.source.Read(ctx, e.Path)
		if err != nil {
			return nil
		}
		if err := s.Index(ctx, e.Path, content); err != nil {
			log.Printf("vectorstore: index %s: %v", e.Path, err)
			return nil
		}
		count++
		return nil
	})
	if walkErr != nil {
		return count, walkErr
	}
	return count, nil
}

// GetVectors retrieves all stored chunks (with vectors) for a given file path.
func (s *Service) GetVectors(ctx context.Context, path string) ([]Chunk, error) {
	if s.store == nil {
		return nil, nil
	}
	return s.store.GetVectors(ctx, path)
}

// Count reports the number of vectors currently in the store.
func (s *Service) Count(ctx context.Context) (int, error) {
	return s.store.Count(ctx)
}

func isMarkdown(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".mdx")
}

// pageTitle resolves the .Title a context template sees: frontmatter `title`,
// else the first level-1 heading, else the filename without its extension.
// Falling back to the filename rather than "" means a template built around
// .Title still produces something useful on an untitled page.
func pageTitle(fm map[string]any, body, path string) string {
	if t, ok := fm["title"].(string); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t)
	}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "# "))
		}
	}
	base := path
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	if idx := strings.LastIndex(base, "."); idx > 0 {
		base = base[:idx]
	}
	return base
}
