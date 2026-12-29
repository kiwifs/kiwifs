package search

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/storage"
	_ "modernc.org/sqlite"
)

var ctxBG = context.Background()

func newTestSQLite(t *testing.T) *SQLite {
	t.Helper()
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestIndexMetaStoresFrontmatter(t *testing.T) {
	s := newTestSQLite(t)

	content := []byte("---\nstatus: published\npriority: high\ntags:\n  - alpha\n  - beta\n---\n# Hello\n")
	if err := s.IndexMeta(ctxBG, "docs/intro.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}

	var fm string
	if err := s.readDB.QueryRow(`SELECT frontmatter FROM file_meta WHERE path = ?`, "docs/intro.md").Scan(&fm); err != nil {
		t.Fatalf("query file_meta: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(fm), &parsed); err != nil {
		t.Fatalf("unmarshal: %v (raw=%s)", err, fm)
	}
	if parsed["status"] != "published" {
		t.Fatalf("status mismatch: %+v", parsed)
	}
	if parsed["priority"] != "high" {
		t.Fatalf("priority mismatch: %+v", parsed)
	}
	tags, ok := parsed["tags"].([]any)
	if !ok || len(tags) != 2 || tags[0] != "alpha" || tags[1] != "beta" {
		t.Fatalf("tags mismatch: %+v", parsed["tags"])
	}
}

func TestIndexMetaExtractsTemplateParameters(t *testing.T) {
	s := newTestSQLite(t)
	content := []byte(`---
title: Prompt
---
Use {{language}} to translate {{text}}.

` + "```" + `
{{ignored}}
` + "```" + `
`)
	if err := s.IndexMeta(ctxBG, "prompts/translate.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}
	var fm string
	if err := s.readDB.QueryRow(`SELECT frontmatter FROM file_meta WHERE path = ?`, "prompts/translate.md").Scan(&fm); err != nil {
		t.Fatalf("query: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(fm), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	params, ok := parsed["parameters"].([]any)
	if !ok || len(params) != 2 {
		t.Fatalf("parameters: %+v", parsed["parameters"])
	}
	if params[0] != "language" || params[1] != "text" {
		t.Fatalf("params order: %+v", params)
	}
	results, err := s.QueryMeta(ctxBG, []MetaFilter{{Field: "$.parameters", Op: "LIKE", Value: "%language%"}}, "", "", 0, 0)
	if err != nil {
		t.Fatalf("QueryMeta: %v", err)
	}
	if len(results) != 1 || results[0].Path != "prompts/translate.md" {
		t.Fatalf("QueryMeta results: %+v", results)
	}
}

func TestIndexMetaUpsert(t *testing.T) {
	s := newTestSQLite(t)

	if err := s.IndexMeta(ctxBG, "page.md", []byte("---\nstatus: draft\n---\nbody\n")); err != nil {
		t.Fatalf("first IndexMeta: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "page.md", []byte("---\nstatus: published\n---\nbody\n")); err != nil {
		t.Fatalf("second IndexMeta: %v", err)
	}
	var n int
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM file_meta WHERE path = ?`, "page.md").Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Fatalf("want 1 row, got %d", n)
	}
	var fm string
	_ = s.readDB.QueryRow(`SELECT frontmatter FROM file_meta WHERE path = ?`, "page.md").Scan(&fm)
	if !contains(fm, `"status":"published"`) {
		t.Fatalf("upsert didn't update: %s", fm)
	}
}

func TestIndexMetaSkipsNonKnowledgeFiles(t *testing.T) {
	s := newTestSQLite(t)
	if err := s.IndexMeta(ctxBG, "assets/diagram.png", []byte("\x89PNG...")); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}
	var n int
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM file_meta`).Scan(&n)
	if n != 0 {
		t.Fatalf("non-markdown should not be indexed, got %d rows", n)
	}
}

func TestRemoveMeta(t *testing.T) {
	s := newTestSQLite(t)
	if err := s.IndexMeta(ctxBG, "a.md", []byte("---\nstatus: draft\n---\n")); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}
	if err := s.RemoveMeta(ctxBG, "a.md"); err != nil {
		t.Fatalf("RemoveMeta: %v", err)
	}
	var n int
	_ = s.readDB.QueryRow(`SELECT COUNT(*) FROM file_meta WHERE path = ?`, "a.md").Scan(&n)
	if n != 0 {
		t.Fatalf("expected row removed, got %d", n)
	}
}

func TestQueryMeta(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string]string{
		"a.md": "---\nstatus: published\npriority: high\nderived-from:\n  - type: run\n    id: run-249\n---\n",
		"b.md": "---\nstatus: published\npriority: low\nderived-from:\n  - type: run\n    id: run-250\n---\n",
		"c.md": "---\nstatus: draft\npriority: high\n---\n",
		"d.md": "---\nstatus: published\npriority: high\nderived-from:\n  - type: run\n    id: run-249\n  - type: commit\n    id: abc123\n---\n",
	}
	for path, body := range files {
		if err := s.IndexMeta(ctxBG, path, []byte(body)); err != nil {
			t.Fatalf("IndexMeta(%s): %v", path, err)
		}
	}

	// Single filter.
	got, err := s.QueryMeta(ctxBG, []MetaFilter{{Field: "$.status", Op: "=", Value: "published"}}, "", "", 0, 0)
	if err != nil {
		t.Fatalf("single filter: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("expected 3 published, got %d: %+v", len(got), got)
	}

	// Two filters (AND).
	got, err = s.QueryMeta(ctxBG, []MetaFilter{
		{Field: "$.status", Op: "=", Value: "published"},
		{Field: "$.priority", Op: "=", Value: "high"},
	}, "", "", 0, 0)
	if err != nil {
		t.Fatalf("two filters: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 results, got %d: %+v", len(got), got)
	}

	// Array query — derived-from[*].id = run-249 must match a.md and d.md.
	got, err = s.QueryMeta(ctxBG, []MetaFilter{{Field: "$.derived-from[*].id", Op: "=", Value: "run-249"}}, "", "", 0, 0)
	if err != nil {
		t.Fatalf("array filter: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 matches for run-249, got %d: %+v", len(got), got)
	}

	// Sort asc by priority. "high" < "low" lexically.
	got, err = s.QueryMeta(ctxBG, nil, "$.priority", "asc", 0, 0)
	if err != nil {
		t.Fatalf("sort: %v", err)
	}
	if len(got) < 3 {
		t.Fatalf("expected at least 3, got %d", len(got))
	}
	if got[0].Frontmatter["priority"] != "high" {
		t.Fatalf("sort order wrong: %+v", got[0])
	}

	// Pagination.
	page, err := s.QueryMeta(ctxBG, nil, "", "", 2, 0)
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page) != 2 {
		t.Fatalf("page1 expected 2, got %d", len(page))
	}
	page2, err := s.QueryMeta(ctxBG, nil, "", "", 2, 2)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) != 2 || page2[0].Path == page[0].Path {
		t.Fatalf("pagination overlapped: %+v / %+v", page, page2)
	}

	// Bad field is rejected.
	if _, err := s.QueryMeta(ctxBG, []MetaFilter{{Field: "status", Op: "=", Value: "x"}}, "", "", 0, 0); err == nil {
		t.Fatalf("expected error for missing $. prefix")
	}
	if _, err := s.QueryMeta(ctxBG, []MetaFilter{{Field: "$.status", Op: "DROP", Value: "x"}}, "", "", 0, 0); err == nil {
		t.Fatalf("expected error for invalid op")
	}
}

func TestQueryMetaBareArrayScalarElements(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string]string{
		"list.md":   "---\ntags:\n  - foo\n  - bar\n---\n",
		"scalar.md": "---\ntags: foo\n---\n",
		"other.md":  "---\ntags:\n  - baz\n---\n",
	}
	for path, body := range files {
		if err := s.IndexMeta(ctxBG, path, []byte(body)); err != nil {
			t.Fatalf("IndexMeta(%s): %v", path, err)
		}
	}

	// Bare [*] must compare j.value directly; json_extract on a bare
	// string element is malformed JSON.
	got, err := s.QueryMeta(ctxBG, []MetaFilter{{Field: "$.tags[*]", Op: "=", Value: "foo"}}, "", "", 0, 0)
	if err != nil {
		t.Fatalf("bare array filter: %v", err)
	}
	paths := map[string]bool{}
	for _, r := range got {
		paths[r.Path] = true
	}
	// json_each over a scalar yields one row, so the scalar form matches too.
	if !paths["list.md"] || !paths["scalar.md"] || paths["other.md"] || len(paths) != 2 {
		t.Fatalf("wrong matches: %v", paths)
	}
}

func TestMaxFrontmatterIntInDirectory(t *testing.T) {
	s := newTestSQLite(t)
	ctx := ctxBG

	if err := s.IndexMeta(ctx, "decisions/one.md", []byte("---\nadr_number: 3\n---\n# One\n")); err != nil {
		t.Fatalf("IndexMeta one: %v", err)
	}
	if err := s.IndexMeta(ctx, "decisions/two.md", []byte("---\nadr_number: 7\n---\n# Two\n")); err != nil {
		t.Fatalf("IndexMeta two: %v", err)
	}
	if err := s.IndexMeta(ctx, "notes/other.md", []byte("---\nadr_number: 99\n---\n# Other\n")); err != nil {
		t.Fatalf("IndexMeta other: %v", err)
	}

	max, err := s.MaxFrontmatterIntInDirectory(ctx, "decisions/", "adr_number")
	if err != nil {
		t.Fatalf("MaxFrontmatterIntInDirectory: %v", err)
	}
	if max != 7 {
		t.Fatalf("max = %d, want 7", max)
	}

	empty, err := s.MaxFrontmatterIntInDirectory(ctx, "missing/", "adr_number")
	if err != nil {
		t.Fatalf("empty dir: %v", err)
	}
	if empty != 0 {
		t.Fatalf("empty max = %d, want 0", empty)
	}

	if _, err := s.MaxFrontmatterIntInDirectory(ctx, "decisions/", "adr_number; DROP TABLE"); err == nil {
		t.Fatalf("expected error for invalid field")
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestConcurrentSearchAndIndex exercises the dual-pool design: readers
// should never observe SQLITE_BUSY while a writer is active, because WAL
// lets them run against a consistent snapshot instead of contending for
// the write lock.
func TestConcurrentSearchAndIndex(t *testing.T) {
	s := newTestSQLite(t)

	// Seed so the FTS index has something to match against.
	for i := 0; i < 20; i++ {
		if err := s.Index(ctxBG, fmt.Sprintf("seed-%d.md", i), []byte("alpha beta gamma")); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	var (
		wg       sync.WaitGroup
		stop     atomic.Bool
		searchN  atomic.Int64
		writeN   atomic.Int64
		firstErr atomic.Value // string
	)

	// 10 concurrent readers, 1 concurrent writer.
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for !stop.Load() {
				if _, err := s.Search(ctxBG, "alpha", 5, 0, ""); err != nil {
					firstErr.CompareAndSwap(nil, err.Error())
					return
				}
				searchN.Add(1)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		i := 0
		for !stop.Load() {
			path := fmt.Sprintf("w/%d.md", i)
			if err := s.Index(ctxBG, path, []byte("alpha beta delta")); err != nil {
				firstErr.CompareAndSwap(nil, err.Error())
				return
			}
			writeN.Add(1)
			i++
		}
	}()

	time.Sleep(500 * time.Millisecond)
	stop.Store(true)
	wg.Wait()

	if v := firstErr.Load(); v != nil {
		t.Fatalf("concurrent op failed: %v", v)
	}
	if searchN.Load() == 0 || writeN.Load() == 0 {
		t.Fatalf("expected some progress on both (reads=%d writes=%d)", searchN.Load(), writeN.Load())
	}
}

// TestReindexBatched commits every reindexBatchSize files so searches are
// unblocked mid-walk. With 1200 files we expect at least one intermediate
// commit — its row count is observable through the readDB during the walk.
func TestReindexBatched(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	// Populate > batchSize files directly on the storage layer before we
	// open SQLite — avoids recursively Index'ing through the writer.
	const total = reindexBatchSize*2 + 100
	for i := 0; i < total; i++ {
		if err := store.Write(context.Background(), fmt.Sprintf("%d.md", i), []byte("content")); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}

	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer s.Close()

	var n int
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM doc_paths`).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != total {
		t.Fatalf("expected %d rows after reindex, got %d", total, n)
	}
}

// TestResyncReconcilesOutOfBandChanges exercises the startup catch-up:
// files written directly to storage (simulating a git pull or restore from
// backup) must show up in the index; files removed behind the server's
// back must disappear from the index.
func TestResyncReconcilesOutOfBandChanges(t *testing.T) {
	s := newTestSQLite(t)

	ctx := context.Background()
	// Stage stale.md in storage + index it, then drop only from storage
	// to simulate the server having missed a delete while it was down.
	if err := s.store.Write(ctx, "stale.md", []byte("# stale page")); err != nil {
		t.Fatalf("store.Write stale: %v", err)
	}
	if err := s.Index(ctx, "stale.md", []byte("# stale page")); err != nil {
		t.Fatalf("Index: %v", err)
	}
	if err := s.store.Delete(ctx, "stale.md"); err != nil {
		t.Fatalf("store.Delete: %v", err)
	}
	// Write fresh.md directly to storage — bypassing Index — to simulate
	// an out-of-band edit (e.g. git pull, backup restore).
	if err := s.store.Write(ctx, "fresh.md", []byte("# fresh page")); err != nil {
		t.Fatalf("store.Write fresh: %v", err)
	}

	added, removed, err := s.Resync(ctx)
	if err != nil {
		t.Fatalf("Resync: %v", err)
	}
	if added != 1 {
		t.Fatalf("expected 1 added, got %d", added)
	}
	if removed != 1 {
		t.Fatalf("expected 1 removed, got %d", removed)
	}

	var count int
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM doc_paths WHERE path = 'fresh.md'`).Scan(&count); err != nil {
		t.Fatalf("count fresh: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected fresh.md to be indexed, got %d rows", count)
	}
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM doc_paths WHERE path = 'stale.md'`).Scan(&count); err != nil {
		t.Fatalf("count stale: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected stale.md to be removed, got %d rows", count)
	}
}

// TestBacklinksDirectoryRelative verifies that a chapter-relative partial-path
// wiki link (which is not one of the target's exact TargetForms) is recognized
// as a backlink via the directory-aware resolver.
func TestBacklinksDirectoryRelative(t *testing.T) {
	s := newTestSQLite(t)

	const idx = "02-arrays-and-strings/_index.md"
	const target = "02-arrays-and-strings/02-two-pointers/reverse-string.md"

	// [[02-two-pointers/reverse-string]] is relative to the _index.md dir; it
	// does not appear verbatim in TargetForms(target).
	idxBody := []byte("# Arrays\nSee [[02-two-pointers/reverse-string]] and [[../foundations/intro]].\n")
	if err := s.Index(ctxBG, idx, idxBody); err != nil {
		t.Fatalf("Index idx: %v", err)
	}
	if err := s.Index(ctxBG, target, []byte("# Reverse String\n")); err != nil {
		t.Fatalf("Index target: %v", err)
	}
	if err := s.IndexLinks(ctxBG, idx, links.Extract(idxBody)); err != nil {
		t.Fatalf("IndexLinks: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, target)
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Path != idx {
		t.Fatalf("expected 1 backlink from %q, got %+v", idx, backlinks)
	}

	// A partial link that resolves elsewhere must NOT be a backlink of target.
	other := "02-arrays-and-strings/02-two-pointers/valid-palindrome.md"
	if err := s.Index(ctxBG, other, []byte("# Valid Palindrome\n")); err != nil {
		t.Fatalf("Index other: %v", err)
	}
	bl2, err := s.Backlinks(ctxBG, other)
	if err != nil {
		t.Fatalf("Backlinks other: %v", err)
	}
	if len(bl2) != 0 {
		t.Fatalf("expected no backlinks for %q, got %+v", other, bl2)
	}
}

// TestRemoveAllClearsEveryTable verifies docs/links/file_meta all drop in a
// single tx so the three indices never diverge after a delete.
func TestRemoveAllClearsEveryTable(t *testing.T) {
	s := newTestSQLite(t)

	content := []byte("---\nstatus: draft\n---\n# hi [[other]]\n")
	if err := s.Index(ctxBG, "a.md", content); err != nil {
		t.Fatalf("Index: %v", err)
	}
	if err := s.IndexLinks(ctxBG, "a.md", []string{"other"}); err != nil {
		t.Fatalf("IndexLinks: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "a.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}
	if err := s.RemoveAll(ctxBG, "a.md"); err != nil {
		t.Fatalf("RemoveAll: %v", err)
	}

	for _, q := range []string{
		`SELECT COUNT(*) FROM doc_paths WHERE path = 'a.md'`,
		`SELECT COUNT(*) FROM links WHERE source = 'a.md'`,
		`SELECT COUNT(*) FROM file_meta WHERE path = 'a.md'`,
	} {
		var n int
		if err := s.readDB.QueryRow(q).Scan(&n); err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if n != 0 {
			t.Fatalf("%q left %d rows", q, n)
		}
	}
}

func TestMigrationFromOldSchema(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	if err := store.Write(context.Background(), "hello.md", []byte("# Hello World\nSome content here")); err != nil {
		t.Fatalf("write: %v", err)
	}

	stateDir := dir + "/.kiwi/state"
	if merr := os.MkdirAll(stateDir, 0755); merr != nil {
		t.Fatalf("mkdir: %v", merr)
	}
	dbPath := stateDir + "/search.db"
	db, err := openTestDB(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	_, err = db.Exec(`CREATE VIRTUAL TABLE docs USING fts5(
		path UNINDEXED, content,
		tokenize = 'porter unicode61 remove_diacritics 1')`)
	if err != nil {
		t.Fatalf("old schema: %v", err)
	}
	_, _ = db.Exec(`INSERT INTO docs(path, content) VALUES ('hello.md', '# Hello World')`)
	db.Close()

	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("NewSQLite after migration: %v", err)
	}
	defer s.Close()

	results, err := s.Search(context.Background(), "hello", 10, 0, "")
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if len(results) == 0 {
		t.Fatalf("expected search results after migration, got 0")
	}
	if results[0].Path != "hello.md" {
		t.Fatalf("expected hello.md, got %s", results[0].Path)
	}
}

func openTestDB(path string) (*sql.DB, error) {
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)", path)
	return sql.Open("sqlite", dsn)
}

func TestBenchmarkContentless(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping benchmark in short mode")
	}
	const fileCount = 1000
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	var totalRaw int64
	for i := 0; i < fileCount; i++ {
		body := fmt.Sprintf(`---
status: published
tags:
  - tag%d
  - common
---
# Document %d — Architecture Decision Record

This is document number %d with realistic content that simulates a real knowledge base.
It contains multiple paragraphs of text covering various engineering topics.

## Context and Problem Statement

We need to decide on the deployment strategy for the new microservices architecture.
The current monolith deployment takes 45 minutes and requires downtime. Kubernetes
offers rolling deployments but adds operational complexity. The team has experience
with Docker but limited exposure to container orchestration at scale.

## Decision Drivers

- Deployment frequency target: 10+ per day
- Zero-downtime requirement from SLA commitments
- Team skill gap in container orchestration and observability
- Budget constraints on infrastructure spend
- Compliance requirements for audit trails and access control

## Considered Options

### Option A: Blue-Green Deployment with Load Balancer

Traditional approach using two identical environments. The load balancer switches
traffic atomically between blue and green. Simple rollback by switching back.
Infrastructure cost doubles since both environments run simultaneously.

### Option B: Kubernetes Rolling Updates

Gradual pod replacement with health checks. Built-in rollback via ReplicaSet history.
Requires investment in monitoring, alerting, and incident response procedures.
Service mesh adds mutual TLS and traffic management capabilities.

### Option C: Serverless Functions

Event-driven architecture using cloud functions. Pay-per-invocation pricing.
Cold start latency concerns for real-time endpoints. Vendor lock-in risk.
Limited debugging and observability tooling compared to containers.

## Technical Implementation Details

Database migrations require careful schema changes with backward compatibility.
The indexing strategy uses B-tree indexes for equality lookups and GIN indexes
for full-text search. Query optimization includes prepared statements, connection
pooling, and read replica routing for analytics workloads.

Performance tuning techniques include caching at multiple layers: application-level
LRU caches, Redis for session state, CDN for static assets, and database query
result caching. Load testing showed the system handles 5000 concurrent requests
with p99 latency under 200ms when properly tuned.

## References

- [[architecture-overview]] — System architecture diagram
- [[deployment-runbook]] — Step-by-step deployment guide
- [[monitoring-setup]] — Grafana dashboards and alert rules
`, i%50, i, i)
		path := fmt.Sprintf("docs/file-%04d.md", i)
		if err := store.Write(context.Background(), path, []byte(body)); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
		totalRaw += int64(len(body))
	}

	start := time.Now()
	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("NewSQLite: %v", err)
	}
	defer s.Close()
	reindexDur := time.Since(start)

	s.writeDB.ExecContext(context.Background(), `PRAGMA wal_checkpoint(TRUNCATE)`)
	dbPath := filepath.Join(dir, ".kiwi", "state", "search.db")
	var dbSize int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if fi, serr := os.Stat(dbPath + suffix); serr == nil {
			dbSize += fi.Size()
		}
	}
	ratio := float64(dbSize) / float64(totalRaw)

	searchStart := time.Now()
	for i := 0; i < 100; i++ {
		if _, err := s.Search(context.Background(), "kubernetes deployment", 20, 0, ""); err != nil {
			t.Fatalf("search: %v", err)
		}
	}
	searchDur := time.Since(searchStart) / 100

	batchStart := time.Now()
	entries := make([]IndexEntry, 100)
	for i := range entries {
		entries[i] = IndexEntry{
			Path:    fmt.Sprintf("batch/b-%d.md", i),
			Content: []byte(fmt.Sprintf("# Batch %d\nBatch content for testing indexing speed.", i)),
		}
	}
	if err := s.IndexBatch(context.Background(), entries); err != nil {
		t.Fatalf("IndexBatch: %v", err)
	}
	batchDur := time.Since(batchStart)

	t.Logf("=== Contentless FTS5 Benchmark ===")
	t.Logf("Files:          %d", fileCount)
	t.Logf("Raw content:    %.2f MB", float64(totalRaw)/(1024*1024))
	t.Logf("DB size:        %.2f MB", float64(dbSize)/(1024*1024))
	t.Logf("Index/raw:      %.2fx", ratio)
	t.Logf("Reindex time:   %s", reindexDur.Round(time.Millisecond))
	t.Logf("Search latency: %s (avg of 100)", searchDur.Round(time.Microsecond))
	t.Logf("IndexBatch 100: %s", batchDur.Round(time.Millisecond))

	if ratio > 2.0 {
		t.Errorf("index/raw ratio %.2fx exceeds 2.0x target (want <1.5x)", ratio)
	}
}

func TestBuildFTS5Query_BareWildcard(t *testing.T) {
	q := buildFTS5Query("*")
	if q != "" {
		t.Fatalf("bare * should be rejected, got %q", q)
	}
	q2 := buildFTS5Query("***")
	if q2 != "" {
		t.Fatalf("*** should be rejected, got %q", q2)
	}
	q3 := buildFTS5Query("* * *")
	if q3 != "" {
		t.Fatalf("'* * *' should be rejected, got %q", q3)
	}
}

func TestBuildFTS5Query_NormalQuery(t *testing.T) {
	q := buildFTS5Query("hello world")
	if q == "" {
		t.Fatal("normal query should not be empty")
	}
}

func TestBuildFTS5Query_PrefixWildcard(t *testing.T) {
	q := buildFTS5Query("kube*")
	if q == "" {
		t.Fatal("prefix wildcard should be allowed")
	}
	if q != "kube*" {
		t.Fatalf("prefix wildcard should pass through: got %q", q)
	}
}

func TestSearch_ExcludesSupersededMemoryStatus(t *testing.T) {
	s := newTestSQLite(t)

	active := []byte(`---
title: Active note
memory_status: active
---
# Memory

zebrabyte active memory page content here.
`)
	superseded := []byte(`---
title: Old note
memory_status: superseded
---
# Memory

zebrabyte superseded memory page content here.
`)
	for path, content := range map[string][]byte{"pages/active.md": active, "pages/old.md": superseded} {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	defaultResults, err := s.Search(ctxBG, "zebrabyte", 10, 0, "")
	if err != nil {
		t.Fatalf("search default: %v", err)
	}
	if len(defaultResults) != 1 || defaultResults[0].Path != "pages/active.md" {
		t.Fatalf("default search should exclude superseded, got %+v", defaultResults)
	}

	allResults, err := s.SearchWithOptions(ctxBG, "zebrabyte", 10, 0, "", SearchOptions{IncludeSuperseded: true})
	if err != nil {
		t.Fatalf("search include superseded: %v", err)
	}
	if len(allResults) != 2 {
		t.Fatalf("include_superseded search want 2 results, got %+v", allResults)
	}
}

func TestSearchWithOptions_FiltersScope(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string][]byte{
		"alice/one.md": []byte("---\nscope: user:alice\n---\n# Alpha\n\nzebrabyte shared note\n"),
		"bob/one.md":   []byte("---\nscope: user:bob\n---\n# Beta\n\nzebrabyte shared note\n"),
		"plain.md":     []byte("# Plain\n\nzebrabyte shared note\n"),
	}
	for path, content := range files {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	results, err := s.SearchWithOptions(ctxBG, "zebrabyte", 10, 0, "", SearchOptions{Scope: "user:alice"})
	if err != nil {
		t.Fatalf("scoped search: %v", err)
	}
	if len(results) != 1 || results[0].Path != "alice/one.md" {
		t.Fatalf("scoped search got %+v, want alice/one.md only", results)
	}

	allResults, err := s.Search(ctxBG, "zebrabyte", 10, 0, "")
	if err != nil {
		t.Fatalf("unscoped search: %v", err)
	}
	if len(allResults) != 3 {
		t.Fatalf("unscoped search should keep all matches, got %+v", allResults)
	}
}

func TestSearchWithOptions_ExcludePrefixes(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string][]byte{
		"projects/atlas/index.md":    []byte("# Atlas\n\nzebrabyte held out\n"),
		"sources/reports/atlas.md":   []byte("# Report\n\nzebrabyte held out\n"),
		"projects/borealis/index.md": []byte("# Borealis\n\nzebrabyte kept\n"),
		"techniques/stacking.md":     []byte("# Stacking\n\nzebrabyte kept\n"),
	}
	for path, content := range files {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	results, err := s.SearchWithOptions(ctxBG, "zebrabyte", 10, 0, "", SearchOptions{
		ExcludePrefixes: []string{"projects/atlas/", "sources/reports/"},
	})
	if err != nil {
		t.Fatalf("excluded search: %v", err)
	}
	got := map[string]bool{}
	for _, r := range results {
		got[r.Path] = true
	}
	if len(got) != 2 || !got["projects/borealis/index.md"] || !got["techniques/stacking.md"] {
		t.Fatalf("got %+v, want the two non-excluded pages", results)
	}
}

// Exclusion runs inside the SQL, before ORDER BY and LIMIT, so a two-slot page
// is filled with the next-best eligible hits instead of coming back short.
// Held-out evaluation depends on this: post-filtering understates every metric.
func TestSearchWithOptions_ExcludeAppliesBeforeLimit(t *testing.T) {
	s := newTestSQLite(t)

	// Two excluded pages score highest (the term appears twice); the two
	// eligible pages mention it once.
	files := map[string][]byte{
		"held/one.md": []byte("# One\n\nzebrabyte zebrabyte\n"),
		"held/two.md": []byte("# Two\n\nzebrabyte zebrabyte\n"),
		"keep/one.md": []byte("# Three\n\nzebrabyte\n"),
		"keep/two.md": []byte("# Four\n\nzebrabyte\n"),
	}
	for path, content := range files {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	results, err := s.SearchWithOptions(ctxBG, "zebrabyte", 2, 0, "", SearchOptions{
		ExcludePrefixes: []string{"held/"},
	})
	if err != nil {
		t.Fatalf("excluded search: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("got %d results, want the limit filled with eligible hits: %+v", len(results), results)
	}
	for _, r := range results {
		if strings.HasPrefix(r.Path, "held/") {
			t.Fatalf("excluded path %q survived", r.Path)
		}
	}
}

// A path containing LIKE wildcards must not widen the exclusion.
func TestSearchWithOptions_ExcludeEscapesWildcards(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string][]byte{
		"a_b/one.md": []byte("# One\n\nzebrabyte\n"),
		"axb/one.md": []byte("# Two\n\nzebrabyte\n"),
	}
	for path, content := range files {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	results, err := s.SearchWithOptions(ctxBG, "zebrabyte", 10, 0, "", SearchOptions{
		ExcludePrefixes: []string{"a_b/"},
	})
	if err != nil {
		t.Fatalf("excluded search: %v", err)
	}
	if len(results) != 1 || results[0].Path != "axb/one.md" {
		t.Fatalf("got %+v; '_' must stay literal", results)
	}
}

func TestFilterByScopePreservesInputOrder(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string][]byte{
		"a.md": []byte("---\nscope: user:alice\n---\n# A\n"),
		"b.md": []byte("---\nscope: user:bob\n---\n# B\n"),
		"c.md": []byte("---\nscope: user:alice\n---\n# C\n"),
	}
	for path, content := range files {
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	got, err := s.FilterByScope(ctxBG, []string{"c.md", "b.md", "a.md"}, "user:alice")
	if err != nil {
		t.Fatalf("FilterByScope: %v", err)
	}
	want := []string{"c.md", "a.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("FilterByScope got %v, want %v", got, want)
	}
}

func TestConfidencesReadsOnlyUsableValues(t *testing.T) {
	s := newTestSQLite(t)

	files := map[string][]byte{
		"high.md":     []byte("---\nconfidence: 0.9\n---\n# High\n"),
		"whole.md":    []byte("---\nconfidence: 1\n---\n# Whole\n"),
		"quoted.md":   []byte("---\nconfidence: \"0.6\"\n---\n# Quoted\n"),
		"zero.md":     []byte("---\nconfidence: 0\n---\n# Zero\n"),
		"tooHigh.md":  []byte("---\nconfidence: 7\n---\n# Too high\n"),
		"unmarked.md": []byte("---\nstatus: draft\n---\n# Unmarked\n"),
	}
	for path, content := range files {
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	got, err := s.Confidences(ctxBG, []string{
		"high.md", "whole.md", "quoted.md", "zero.md", "tooHigh.md", "unmarked.md", "missing.md",
	})
	if err != nil {
		t.Fatalf("Confidences: %v", err)
	}
	want := map[string]float64{"high.md": 0.9, "whole.md": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Confidences = %v, want %v", got, want)
	}

	empty, err := s.Confidences(ctxBG, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("Confidences(nil) = %v, %v; want an empty map", empty, err)
	}
}

func TestConfidence(t *testing.T) {
	for _, tc := range []struct {
		in   any
		want float64
		ok   bool
	}{
		{0.5, 0.5, true},
		{1, 1, true},
		{int64(1), 1, true},
		{0.0, 0, false},
		{-0.2, 0, false},
		{1.5, 0, false},
		{"0.6", 0, false},
		{nil, 0, false},
	} {
		got, ok := Confidence(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Confidence(%#v) = %v, %v; want %v, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSearchWithOptionsRecencyWeightRanksNewest(t *testing.T) {
	s := newTestSQLite(t)

	for path, content := range map[string][]byte{
		"old.md": []byte("# Old\n\nkiwi memory alpha shared content.\n"),
		"new.md": []byte("# New\n\nkiwi memory alpha shared content.\n"),
	} {
		if err := s.Index(ctxBG, path, content); err != nil {
			t.Fatalf("index %s: %v", path, err)
		}
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("index meta %s: %v", path, err)
		}
	}

	oldTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	newTime := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC).Format(time.RFC3339)
	if _, err := s.writeDB.ExecContext(ctxBG, `UPDATE file_meta SET updated_at = ? WHERE path = ?`, oldTime, "old.md"); err != nil {
		t.Fatalf("set old updated_at: %v", err)
	}
	if _, err := s.writeDB.ExecContext(ctxBG, `UPDATE file_meta SET updated_at = ? WHERE path = ?`, newTime, "new.md"); err != nil {
		t.Fatalf("set new updated_at: %v", err)
	}

	got, err := s.SearchWithOptions(ctxBG, "kiwi memory alpha", 10, 0, "", SearchOptions{RecencyWeight: 1})
	if err != nil {
		t.Fatalf("search with recency: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 results, got %+v", got)
	}
	if got[0].Path != "new.md" {
		t.Fatalf("newest result should rank first, got %+v", got)
	}
	if got[0].Score <= got[1].Score {
		t.Fatalf("newest result should have higher score, got %+v", got)
	}
}

func TestIndexMetaContradictsBacklinks(t *testing.T) {
	s := newTestSQLite(t)

	pageA := []byte(`---
memory_kind: semantic
contradicts: pages/b.md
---
# A contradicts B
`)
	pageB := []byte(`---
memory_kind: semantic
---
# B
`)

	if err := s.IndexLinks(ctxBG, "pages/a.md", nil); err != nil {
		t.Fatalf("IndexLinks a: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/a.md", pageA); err != nil {
		t.Fatalf("IndexMeta a: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/b.md", pageB); err != nil {
		t.Fatalf("IndexMeta b: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 {
		t.Fatalf("backlinks: %+v", backlinks)
	}
	if backlinks[0].Path != "pages/a.md" {
		t.Fatalf("source path: got %q", backlinks[0].Path)
	}
	if backlinks[0].Relation != links.RelationContradicts {
		t.Fatalf("relation: got %q want contradicts", backlinks[0].Relation)
	}

	var relCount int
	if err := s.readDB.QueryRow(`SELECT COUNT(*) FROM links WHERE relation = 'contradicts'`).Scan(&relCount); err != nil {
		t.Fatalf("count contradicts links: %v", err)
	}
	if relCount != 1 {
		t.Fatalf("contradicts link rows: got %d", relCount)
	}
}

func TestIndexMetaClearsContradicts(t *testing.T) {
	s := newTestSQLite(t)

	withContradicts := []byte(`---
memory_kind: semantic
contradicts: pages/b.md
---
# A contradicts B
`)
	withoutContradicts := []byte(`---
memory_kind: semantic
---
# A no longer contradicts B
`)

	if err := s.IndexMeta(ctxBG, "pages/a.md", withContradicts); err != nil {
		t.Fatalf("IndexMeta with contradicts: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/b.md", []byte("---\nmemory_kind: semantic\n---\n# B\n")); err != nil {
		t.Fatalf("IndexMeta b: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != links.RelationContradicts {
		t.Fatalf("expected contradicts backlink, got %+v", backlinks)
	}

	if err := s.IndexMeta(ctxBG, "pages/a.md", withoutContradicts); err != nil {
		t.Fatalf("IndexMeta without contradicts: %v", err)
	}
	backlinks, err = s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks after clear: %v", err)
	}
	if len(backlinks) != 0 {
		t.Fatalf("contradicts should be cleared, got %+v", backlinks)
	}
}

func TestReindexContradictsBacklinks(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	pageA := []byte(`---
memory_kind: semantic
contradicts: pages/b.md
---
# A contradicts B
`)
	pageB := []byte(`---
memory_kind: semantic
---
# B
`)
	if err := store.Write(ctxBG, "pages/a.md", pageA); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if err := store.Write(ctxBG, "pages/b.md", pageB); err != nil {
		t.Fatalf("write b: %v", err)
	}

	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer s.Close()

	count, err := s.Reindex(ctxBG)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if count != 2 {
		t.Fatalf("reindexed %d files, want 2", count)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 {
		t.Fatalf("backlinks: %+v", backlinks)
	}
	if backlinks[0].Path != "pages/a.md" {
		t.Fatalf("source path: got %q", backlinks[0].Path)
	}
	if backlinks[0].Relation != links.RelationContradicts {
		t.Fatalf("relation: got %q want contradicts", backlinks[0].Relation)
	}
}

func TestIndexMetaSupersedesBacklinks(t *testing.T) {
	s := newTestSQLite(t)

	pageNew := []byte(`---
status: accepted
supersedes: "[[pages/adr-012.md]]"
---
# ADR-047
`)
	pageOld := []byte(`---
status: superseded
---
# ADR-012
`)

	if err := s.IndexMeta(ctxBG, "pages/adr-047.md", pageNew); err != nil {
		t.Fatalf("IndexMeta new: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/adr-012.md", pageOld); err != nil {
		t.Fatalf("IndexMeta old: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/adr-012.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 {
		t.Fatalf("backlinks: %+v", backlinks)
	}
	if backlinks[0].Path != "pages/adr-047.md" {
		t.Fatalf("source path: got %q", backlinks[0].Path)
	}
	if backlinks[0].Relation != links.RelationSupersedes {
		t.Fatalf("relation: got %q want supersedes", backlinks[0].Relation)
	}

	edges, err := s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	found := false
	for _, e := range edges {
		if e.Source == "pages/adr-047.md" && e.Target == "pages/adr-012.md" && e.Relation == links.RelationSupersedes {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("graph missing supersedes edge: %+v", edges)
	}
}

func TestIndexMetaSupersededByBacklinks(t *testing.T) {
	s := newTestSQLite(t)

	pageOld := []byte(`---
status: superseded
superseded_by: pages/adr-047.md
---
# ADR-012
`)
	pageNew := []byte(`---
status: accepted
---
# ADR-047
`)

	if err := s.IndexMeta(ctxBG, "pages/adr-012.md", pageOld); err != nil {
		t.Fatalf("IndexMeta old: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/adr-047.md", pageNew); err != nil {
		t.Fatalf("IndexMeta new: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/adr-047.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 {
		t.Fatalf("backlinks: %+v", backlinks)
	}
	if backlinks[0].Path != "pages/adr-012.md" {
		t.Fatalf("source path: got %q", backlinks[0].Path)
	}
	if backlinks[0].Relation != links.RelationSupersededBy {
		t.Fatalf("relation: got %q want superseded_by", backlinks[0].Relation)
	}
}

func TestIndexMetaSupersedesStringAndArrayValues(t *testing.T) {
	s := newTestSQLite(t)

	pageA := []byte(`---
supersedes: pages/b.md
---
# A
`)
	pageB := []byte(`---
supersedes: ["pages/c.md", "[[pages/d.md]]"]
---
# B
`)
	for path, content := range map[string][]byte{
		"pages/a.md": pageA,
		"pages/b.md": pageB,
		"pages/c.md": []byte("---\n---\n# C\n"),
		"pages/d.md": []byte("---\n---\n# D\n"),
	} {
		if err := s.IndexMeta(ctxBG, path, content); err != nil {
			t.Fatalf("IndexMeta %s: %v", path, err)
		}
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks b: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != links.RelationSupersedes {
		t.Fatalf("supersedes string backlink: %+v", backlinks)
	}

	for _, target := range []string{"pages/c.md", "pages/d.md"} {
		backlinks, err = s.Backlinks(ctxBG, target)
		if err != nil {
			t.Fatalf("Backlinks %s: %v", target, err)
		}
		if len(backlinks) != 1 || backlinks[0].Relation != links.RelationSupersedes {
			t.Fatalf("supersedes array backlink for %s: %+v", target, backlinks)
		}
	}
}

func TestIndexMetaClearsSupersedes(t *testing.T) {
	s := newTestSQLite(t)

	withSupersedes := []byte(`---
supersedes: pages/b.md
---
# A supersedes B
`)
	withoutSupersedes := []byte(`---
---
# A no longer supersedes B
`)

	if err := s.IndexMeta(ctxBG, "pages/a.md", withSupersedes); err != nil {
		t.Fatalf("IndexMeta with supersedes: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/b.md", []byte("---\n---\n# B\n")); err != nil {
		t.Fatalf("IndexMeta b: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != links.RelationSupersedes {
		t.Fatalf("expected supersedes backlink, got %+v", backlinks)
	}

	if err := s.IndexMeta(ctxBG, "pages/a.md", withoutSupersedes); err != nil {
		t.Fatalf("IndexMeta without supersedes: %v", err)
	}
	backlinks, err = s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks after clear: %v", err)
	}
	if len(backlinks) != 0 {
		t.Fatalf("supersedes should be cleared, got %+v", backlinks)
	}
}

func TestReindexSupersedesBacklinks(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	pageNew := []byte(`---
supersedes: pages/adr-012.md
---
# ADR-047
`)
	pageOld := []byte(`---
status: superseded
---
# ADR-012
`)
	if err := store.Write(ctxBG, "pages/adr-047.md", pageNew); err != nil {
		t.Fatalf("write new: %v", err)
	}
	if err := store.Write(ctxBG, "pages/adr-012.md", pageOld); err != nil {
		t.Fatalf("write old: %v", err)
	}

	s, err := NewSQLite(dir, store)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer s.Close()

	count, err := s.Reindex(ctxBG)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if count != 2 {
		t.Fatalf("reindexed %d files, want 2", count)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/adr-012.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 {
		t.Fatalf("backlinks: %+v", backlinks)
	}
	if backlinks[0].Path != "pages/adr-047.md" {
		t.Fatalf("source path: got %q", backlinks[0].Path)
	}
	if backlinks[0].Relation != links.RelationSupersedes {
		t.Fatalf("relation: got %q want supersedes", backlinks[0].Relation)
	}
}

func TestIndexMetaTypedFieldsBacklinks(t *testing.T) {
	s := newTestSQLite(t)
	s.typedLinkFields = []string{"contradicts", "cites", "supersedes"}

	pageA := []byte("---\ncites: pages/b.md\nsupersedes: \"[[pages/c.md]]\"\n---\n# A\n")
	pageB := []byte("---\n---\n# B\n")
	pageC := []byte("---\n---\n# C\n")

	if err := s.IndexMeta(ctxBG, "pages/a.md", pageA); err != nil {
		t.Fatalf("IndexMeta a: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/b.md", pageB); err != nil {
		t.Fatalf("IndexMeta b: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/c.md", pageC); err != nil {
		t.Fatalf("IndexMeta c: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks b: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != "cites" {
		t.Fatalf("cites backlink: %+v", backlinks)
	}

	backlinks, err = s.Backlinks(ctxBG, "pages/c.md")
	if err != nil {
		t.Fatalf("Backlinks c: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != "supersedes" {
		t.Fatalf("supersedes backlink: %+v", backlinks)
	}
}

func TestIndexMetaClearsTypedField(t *testing.T) {
	s := newTestSQLite(t)
	s.typedLinkFields = []string{"cites"}

	withCites := []byte("---\ncites: pages/b.md\n---\n# A\n")
	withoutCites := []byte("---\n---\n# A\n")

	if err := s.IndexMeta(ctxBG, "pages/a.md", withCites); err != nil {
		t.Fatalf("IndexMeta with cites: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/b.md", []byte("---\n---\n# B\n")); err != nil {
		t.Fatalf("IndexMeta b: %v", err)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != "cites" {
		t.Fatalf("expected cites backlink, got %+v", backlinks)
	}

	if err := s.IndexMeta(ctxBG, "pages/a.md", withoutCites); err != nil {
		t.Fatalf("IndexMeta without cites: %v", err)
	}
	backlinks, err = s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks after clear: %v", err)
	}
	if len(backlinks) != 0 {
		t.Fatalf("cites should be cleared, got %+v", backlinks)
	}
}

func TestAllEdgesIncludesTypedRelations(t *testing.T) {
	s := newTestSQLite(t)
	s.typedLinkFields = []string{"cites"}

	content := []byte("---\ncites: pages/b.md\n---\nSee [[pages/c.md]].\n")
	if err := s.IndexLinks(ctxBG, "pages/a.md", links.Extract(content)); err != nil {
		t.Fatalf("IndexLinks: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/a.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}

	edges, err := s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	relations := map[string]string{}
	for _, e := range edges {
		if e.Source == "pages/a.md" {
			relations[e.Target] = e.Relation
		}
	}
	if relations["pages/c.md"] != "" {
		t.Fatalf("wiki edge relation: %+v", relations)
	}
	if relations["pages/b.md"] != "cites" {
		t.Fatalf("typed edge relation: %+v", relations)
	}
}

func TestReindexTypedFieldsBacklinks(t *testing.T) {
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}

	pageA := []byte("---\ncites: pages/b.md\n---\n# A cites B\n")
	pageB := []byte("---\n---\n# B\n")
	if err := store.Write(ctxBG, "pages/a.md", pageA); err != nil {
		t.Fatalf("write a: %v", err)
	}
	if err := store.Write(ctxBG, "pages/b.md", pageB); err != nil {
		t.Fatalf("write b: %v", err)
	}

	s, err := NewSQLiteWithTypedFields(dir, store, []string{"cites"})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer s.Close()

	count, err := s.Reindex(ctxBG)
	if err != nil {
		t.Fatalf("Reindex: %v", err)
	}
	if count != 2 {
		t.Fatalf("reindexed %d files, want 2", count)
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/b.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != "cites" {
		t.Fatalf("backlinks: %+v", backlinks)
	}
}

func TestIndexMetaClearsRemovedTypedFieldConfig(t *testing.T) {
	s := newTestSQLite(t)
	s.typedLinkFields = []string{"cites", "extends"}

	content := []byte("---\ncites: pages/b.md\nextends: pages/c.md\n---\n# A\n")
	if err := s.IndexMeta(ctxBG, "pages/a.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}

	edges, err := s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	relations := map[string]string{}
	for _, e := range edges {
		if e.Source == "pages/a.md" {
			relations[e.Target] = e.Relation
		}
	}
	if relations["pages/b.md"] != "cites" || relations["pages/c.md"] != "extends" {
		t.Fatalf("initial typed edges: %+v", relations)
	}

	// Simulate shrinking [links] typed_fields — extends links must not linger.
	s.typedLinkFields = []string{"cites"}
	if err := s.IndexMeta(ctxBG, "pages/a.md", content); err != nil {
		t.Fatalf("IndexMeta after config shrink: %v", err)
	}

	edges, err = s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges after shrink: %v", err)
	}
	relations = map[string]string{}
	for _, e := range edges {
		if e.Source == "pages/a.md" {
			relations[e.Target] = e.Relation
		}
	}
	if relations["pages/c.md"] != "" {
		t.Fatalf("extends edge should be cleared after field removed from config, got %+v", relations)
	}
	if relations["pages/b.md"] != "cites" {
		t.Fatalf("cites edge should remain, got %+v", relations)
	}
}

func TestIndexMetaClearsRemovedTypedFieldFromFrontmatter(t *testing.T) {
	s := newTestSQLite(t)
	s.typedLinkFields = []string{"cites", "extends"}

	initial := []byte("---\ncites: pages/b.md\nextends: pages/c.md\n---\n# A\n")
	if err := s.IndexMeta(ctxBG, "pages/a.md", initial); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}

	updated := []byte("---\ncites: pages/b.md\n---\n# A\n")
	if err := s.IndexMeta(ctxBG, "pages/a.md", updated); err != nil {
		t.Fatalf("IndexMeta after field removed: %v", err)
	}

	edges, err := s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	relations := map[string]string{}
	for _, e := range edges {
		if e.Source == "pages/a.md" {
			relations[e.Target] = e.Relation
		}
	}
	if relations["pages/c.md"] != "" {
		t.Fatalf("extends edge should be cleared when frontmatter drops field, got %+v", relations)
	}
	if relations["pages/b.md"] != "cites" {
		t.Fatalf("cites edge should remain, got %+v", relations)
	}
}

func TestIssue323TypedFieldsAcceptance(t *testing.T) {
	// Covers issue #323 acceptance: all configured UC fields, string + array
	// values, missing fields ignored, contradicts default preserved.
	fields := []string{"supersedes", "superseded_by", "variant_of", "cites", "extends", "services"}
	dir := t.TempDir()
	store, err := storage.NewLocal(dir)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	s, err := NewSQLiteWithTypedFields(dir, store, fields)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer s.Close()

	content := []byte(`---
supersedes: "[[pages/old-adr.md]]"
superseded_by: pages/new-adr.md
variant_of: ["[[pages/base-prompt.md]]", "pages/alt-prompt.md"]
cites: pages/paper.md
extends: []
services: "[[runbooks/oncall.md|on-call]]"
title: acceptance fixture
---
See [[pages/peer.md]] in the body.
`)
	if err := s.IndexLinks(ctxBG, "pages/fixture.md", links.Extract(content)); err != nil {
		t.Fatalf("IndexLinks: %v", err)
	}
	if err := s.IndexMeta(ctxBG, "pages/fixture.md", content); err != nil {
		t.Fatalf("IndexMeta: %v", err)
	}

	wantTyped := map[string]string{
		"pages/old-adr.md":     "supersedes",
		"pages/new-adr.md":     "superseded_by",
		"pages/base-prompt.md": "variant_of",
		"pages/alt-prompt.md":  "variant_of",
		"pages/paper.md":       "cites",
		"runbooks/oncall.md":   "services",
	}
	edges, err := s.AllEdges(ctxBG)
	if err != nil {
		t.Fatalf("AllEdges: %v", err)
	}
	gotTyped := map[string]string{}
	var wikiTarget string
	for _, e := range edges {
		if e.Source != "pages/fixture.md" {
			continue
		}
		if e.Relation == "" {
			wikiTarget = e.Target
			continue
		}
		gotTyped[e.Target] = e.Relation
	}
	if wikiTarget != "pages/peer.md" {
		t.Fatalf("wiki link target: got %q want pages/peer.md", wikiTarget)
	}
	if len(gotTyped) != len(wantTyped) {
		t.Fatalf("typed edges: got %+v want %+v", gotTyped, wantTyped)
	}
	for target, rel := range wantTyped {
		if gotTyped[target] != rel {
			t.Fatalf("target %q: got relation %q want %q", target, gotTyped[target], rel)
		}
	}

	backlinks, err := s.Backlinks(ctxBG, "pages/paper.md")
	if err != nil {
		t.Fatalf("Backlinks: %v", err)
	}
	if len(backlinks) != 1 || backlinks[0].Relation != "cites" || backlinks[0].Path != "pages/fixture.md" {
		t.Fatalf("cites backlink: %+v", backlinks)
	}

	// Default config keeps contradicts when typed_fields is unset.
	defaultCfg := newTestSQLite(t)
	contradictsPage := []byte("---\ncontradicts: pages/target.md\n---\n# note\n")
	if err := defaultCfg.IndexMeta(ctxBG, "pages/note.md", contradictsPage); err != nil {
		t.Fatalf("IndexMeta contradicts: %v", err)
	}
	bl, err := defaultCfg.Backlinks(ctxBG, "pages/target.md")
	if err != nil {
		t.Fatalf("Backlinks contradicts: %v", err)
	}
	if len(bl) != 1 || bl[0].Relation != links.RelationContradicts {
		t.Fatalf("contradicts backlink: %+v", bl)
	}
}

func TestSearchQuizHidesAnswers(t *testing.T) {
	s := newTestSQLite(t)
	body := []byte("# Delivery\n\n> [!quiz single] What comes first in the interview?\n> - [x] Requirements xyzzy\n> - [ ] Drawing\n\nLater prose.\n")
	if err := s.store.Write(ctxBG, "guide.md", body); err != nil {
		t.Fatal(err)
	}
	if err := s.Index(ctxBG, "guide.md", body); err != nil {
		t.Fatal(err)
	}
	hidden, err := s.Search(ctxBG, "xyzzy", 10, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(hidden) != 0 {
		t.Fatalf("answer leaked into search: %+v", hidden)
	}
	found, err := s.Search(ctxBG, "interview", 10, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 {
		t.Fatalf("question not indexed: %+v", found)
	}
	if strings.Contains(found[0].Snippet, "xyzzy") {
		t.Fatalf("snippet leaked answer: %s", found[0].Snippet)
	}
	if !strings.Contains(found[0].Snippet, "interview") {
		t.Fatalf("snippet = %q", found[0].Snippet)
	}
}

func TestSpaceBacklinksExactAcrossIndexModes(t *testing.T) {
	s := newTestSQLite(t)
	const body = "[[space:Lab/Specs#Disk]] [[space:lab/Specs]] [[space:Lab/specs]] [[space:Lab/Specs.md#Other|alias]] [[space:Lab/../Specs]] [[space:Lab/nested/Specs]]"
	if err := s.store.Write(ctxBG, "src.md", []byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := s.IndexLinks(ctxBG, "src.md", links.Extract([]byte(body))); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"incremental", "rebuild"} {
		if mode == "rebuild" {
			if _, err := s.Reindex(ctxBG); err != nil {
				t.Fatal(err)
			}
		}
		for _, tc := range []struct {
			name, path string
			count      int
		}{{"Lab", "Specs.md", 2}, {"lab", "Specs.md", 1}, {"Lab", "specs.md", 1}, {"Lab", "nested/Specs.md", 1}} {
			got, err := s.SpaceBacklinks(ctxBG, tc.name, tc.path)
			if err != nil || len(got) != 1 || got[0].Path != "src.md" || got[0].Count != tc.count {
				t.Fatalf("%s %+v: %v, %v", mode, tc, got, err)
			}
		}
		for _, path := range []string{"Specs.md", "space:Lab/Specs.md"} {
			if got, err := s.Backlinks(ctxBG, path); err != nil || len(got) != 0 {
				t.Fatalf("%s: leaked into local backlinks %v %v", mode, got, err)
			}
		}
	}
	if err := s.RemoveLinks(ctxBG, "src.md"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.SpaceBacklinks(ctxBG, "Lab", "Specs.md"); err != nil || len(got) != 0 {
		t.Fatalf("after removal: %v %v", got, err)
	}
}

func TestRepairedLocalSpaceBacklinks(t *testing.T) {
	s := newTestSQLite(t)
	for _, raw := range []string{"/space:Home/Specs#Disk", "/space:Home/Specs.md#Disk"} {
		if err := s.IndexLinks(ctxBG, "Index.md", []string{raw, "space:Home/Specs#Disk"}); err != nil {
			t.Fatal(err)
		}
		got, err := s.Backlinks(ctxBG, "/space:Home/Specs.md")
		if err != nil || len(got) != 1 || got[0].Path != "Index.md" || got[0].Count != 1 {
			t.Fatalf("%q local backlinks %v, %v", raw, got, err)
		}
	}
}
