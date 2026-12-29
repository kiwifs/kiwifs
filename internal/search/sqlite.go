package search

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/markdown"
	"github.com/kiwifs/kiwifs/internal/storage"
	_ "modernc.org/sqlite"
)

func placeholders(n int) string {
	s := make([]string, n)
	for i := range s {
		s[i] = "?"
	}
	return strings.Join(s, ",")
}

func scanMetaRows(rows *sql.Rows) ([]MetaResult, error) {
	var out []MetaResult
	for rows.Next() {
		var path, raw string
		if err := rows.Scan(&path, &raw); err != nil {
			return nil, err
		}
		fm := map[string]any{}
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &fm)
		}
		out = append(out, MetaResult{Path: path, Frontmatter: fm})
	}
	return out, rows.Err()
}

type trustCoeffs struct {
	verified, deprecated, outdated, sot, confScale float64
}

func trustBoost(fm map[string]any, c trustCoeffs) float64 {
	boost := 1.0
	if status, _ := fm["status"].(string); status != "" {
		switch strings.ToLower(status) {
		case "verified":
			boost *= c.verified
		case "deprecated":
			boost *= c.deprecated
		case "outdated":
			boost *= c.outdated
		}
	}
	if sot, ok := fm["source-of-truth"]; ok {
		if b, isBool := sot.(bool); isBool && b {
			boost *= c.sot
		}
	}
	if cv, ok := Confidence(fm["confidence"]); ok {
		boost *= 1.0 + c.confScale*cv
	}
	return boost
}

var (
	hardCoeffs = trustCoeffs{2.0, 0.1, 0.3, 3.0, 1.0}
	softCoeffs = trustCoeffs{1.2, 0.5, 0.7, 1.4, 0.3}
)

func pathRowID(path string) int64 {
	h := fnv.New64a()
	h.Write([]byte(path))
	return int64(h.Sum64() >> 1)
}

// SQLite is a Searcher backed by SQLite FTS5. Pure-Go (no CGo).
// The index lives at <root>/.kiwi/state/search.db and is fully rebuildable
// from the files — if it ever drifts, `Reindex()` wipes and re-populates.
//
// Two pools share the same underlying DB file (WAL makes this safe):
//
//	writeDB — SetMaxOpenConns(1). Serialises every writer at the Go pool
//	          boundary, so there's never more than one writer in the SQLite
//	          engine at once. FTS5 and the regular tables see each DML/DDL
//	          run to completion before the next one starts, which is what
//	          the engine wants anyway, and we avoid the SQLITE_BUSY retries
//	          that crop up when two writers race for the WAL write lock.
//
//	readDB —  SetMaxOpenConns(N). WAL readers are MVCC-style: they see a
//	          consistent snapshot even while a writer is mid-transaction,
//	          so searches never wait on indexing to finish. Opened with
//	          `query_only=1` so a bug in this layer can't silently mutate
//	          through the read pool.
type SQLite struct {
	root                 string
	store                storage.Storage   // reindex source; keeps the search layer storage-agnostic
	writeDB              *sql.DB           // MaxOpenConns=1 — every write/DDL
	readDB               *sql.DB           // MaxOpenConns=N — read-only snapshot reads
	computedFields       bool              // when true, _word_count etc. are injected into frontmatter
	customComputedFields map[string]string // user-defined computed fields: key → expression
	typedLinkFields      []string          // frontmatter fields indexed as typed links
}

// NewSQLite opens (or creates) the FTS5 index at <root>/.kiwi/state/search.db.
// The Storage is used as the reindex source so non-local backends (future
// S3-backed or network-FS storage) don't need to reimplement the walk.
// If the index is empty on open, it reindexes everything the store yields.
// customComputed maps user-defined field names to expressions evaluated at
// index time (e.g. "quality_score" → "(word_count > 100) * 0.3").
func NewSQLite(root string, store storage.Storage, customComputed ...map[string]string) (*SQLite, error) {
	return NewSQLiteWithTypedFields(root, store, nil, customComputed...)
}

func NewSQLiteWithTypedFields(root string, store storage.Storage, typedLinkFields []string, customComputed ...map[string]string) (*SQLite, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve root: %w", err)
	}

	stateDir := filepath.Join(abs, ".kiwi", "state")
	if err := os.MkdirAll(stateDir, 0755); err != nil {
		return nil, fmt.Errorf("create state dir: %w", err)
	}
	dbPath := filepath.Join(stateDir, "search.db")

	// _pragma args are honoured by modernc.org/sqlite on connection open.
	// WAL + NORMAL synchronous is the standard "fast + durable enough" combo;
	// busy_timeout covers the rare case where the writer is upgrading the
	// WAL and a reader briefly contends for the shared lock.
	const basePragmas = "_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)"
	writeDSN := fmt.Sprintf("file:%s?%s", dbPath, basePragmas)
	writeDB, err := sql.Open("sqlite", writeDSN)
	if err != nil {
		return nil, fmt.Errorf("open sqlite write pool: %w", err)
	}
	writeDB.SetMaxOpenConns(1)
	writeDB.SetMaxIdleConns(1)

	// query_only makes the engine reject INSERT/UPDATE/DELETE/DDL on this
	// connection — useful as a correctness guard, but more importantly it's
	// how we signal that these connections are only ever in the "reader"
	// role of the WAL protocol.
	readDSN := fmt.Sprintf("file:%s?%s&_pragma=query_only(1)", dbPath, basePragmas)
	readDB, err := sql.Open("sqlite", readDSN)
	if err != nil {
		writeDB.Close()
		return nil, fmt.Errorf("open sqlite read pool: %w", err)
	}
	readers := runtime.NumCPU()
	if readers < 4 {
		readers = 4
	}
	readDB.SetMaxOpenConns(readers)
	readDB.SetMaxIdleConns(readers)

	var ccf map[string]string
	if len(customComputed) > 0 && customComputed[0] != nil {
		ccf = customComputed[0]
	}
	if len(typedLinkFields) == 0 {
		typedLinkFields = links.DefaultTypedLinkFields()
	}
	typedLinkFields = links.SanitizeTypedLinkFields(typedLinkFields)
	s := &SQLite{root: abs, store: store, writeDB: writeDB, readDB: readDB, computedFields: true, customComputedFields: ccf, typedLinkFields: typedLinkFields}

	// Construction has no caller ctx — the schema bootstrap and initial
	// reindex run with Background. Production calls pass a real ctx.
	ctx := context.Background()
	if err := s.createSchema(ctx); err != nil {
		writeDB.Close()
		readDB.Close()
		return nil, err
	}

	empty, err := s.isEmpty(ctx)
	if err != nil {
		writeDB.Close()
		readDB.Close()
		return nil, err
	}
	if empty {
		start := time.Now()
		n, err := s.reindexLocked(ctx)
		if err != nil {
			log.Printf("kiwifs search: initial reindex failed: %v", err)
		} else {
			log.Printf("kiwifs search: indexed %d files in %s", n, time.Since(start).Round(time.Millisecond))
		}
	}

	return s, nil
}

func (s *SQLite) createSchema(ctx context.Context) error {
	if err := s.migrateContentless(ctx); err != nil {
		return err
	}

	const ddl = `
CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(
	path UNINDEXED,
	content,
	content='',
	tokenize = 'porter unicode61 remove_diacritics 1'
);
CREATE TABLE IF NOT EXISTS doc_paths (
	rowid INTEGER PRIMARY KEY,
	path TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS links (
	source TEXT NOT NULL,
	target TEXT NOT NULL,
	target_lc TEXT NOT NULL,
	relation TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (source, target_lc, relation)
);
CREATE INDEX IF NOT EXISTS idx_links_target_lc ON links(target_lc);
CREATE TABLE IF NOT EXISTS file_meta (
	path TEXT PRIMARY KEY,
	frontmatter TEXT NOT NULL DEFAULT '{}',
	tasks TEXT NOT NULL DEFAULT '[]',
	updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_meta_status ON file_meta(json_extract(frontmatter, '$.status'));
CREATE INDEX IF NOT EXISTS idx_meta_owner ON file_meta(json_extract(frontmatter, '$.owner'));
CREATE INDEX IF NOT EXISTS idx_meta_confidence ON file_meta(json_extract(frontmatter, '$.confidence'));
CREATE INDEX IF NOT EXISTS idx_meta_source_of_truth ON file_meta(json_extract(frontmatter, '$.source-of-truth'));
CREATE INDEX IF NOT EXISTS idx_meta_reviewed ON file_meta(json_extract(frontmatter, '$.reviewed'));
CREATE INDEX IF NOT EXISTS idx_meta_next_review ON file_meta(json_extract(frontmatter, '$.next-review'));
CREATE INDEX IF NOT EXISTS idx_meta_visibility ON file_meta(json_extract(frontmatter, '$.visibility'));
CREATE INDEX IF NOT EXISTS idx_meta_type ON file_meta(json_extract(frontmatter, '$.type'));
CREATE INDEX IF NOT EXISTS idx_meta_priority ON file_meta(json_extract(frontmatter, '$.priority'));
CREATE INDEX IF NOT EXISTS idx_meta_assignee ON file_meta(json_extract(frontmatter, '$.assignee'));
CREATE INDEX IF NOT EXISTS idx_meta_claimed_by ON file_meta(json_extract(frontmatter, '$.claimed-by'));
CREATE INDEX IF NOT EXISTS idx_meta_memory_status ON file_meta(json_extract(frontmatter, '$.memory_status'));
CREATE TABLE IF NOT EXISTS page_records (
	path TEXT NOT NULL,
	block_index INTEGER NOT NULL,
	kind TEXT NOT NULL,
	record_index INTEGER NOT NULL,
	json TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (path, block_index, record_index)
);
CREATE INDEX IF NOT EXISTS idx_page_records_kind ON page_records(kind);
CREATE INDEX IF NOT EXISTS idx_page_records_path ON page_records(path);
-- provenance holds one row per claim directive. It is deliberately
-- column-for-column identical to page_records so the DQL compiler can drive
-- either table from one code path; kind carries the claim's evidence class,
-- block_index is unused (always 0) and record_index is the claim's position
-- on the page.
-- Not to be confused with internal/claims, which is task leasing.
CREATE TABLE IF NOT EXISTS provenance (
	path TEXT NOT NULL,
	block_index INTEGER NOT NULL,
	kind TEXT NOT NULL,
	record_index INTEGER NOT NULL,
	json TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (path, block_index, record_index)
);
CREATE INDEX IF NOT EXISTS idx_provenance_kind ON provenance(kind);
CREATE INDEX IF NOT EXISTS idx_provenance_path ON provenance(path);
CREATE TABLE IF NOT EXISTS failed_searches (
	query TEXT NOT NULL,
	search_type TEXT NOT NULL DEFAULT 'search',
	count INTEGER NOT NULL DEFAULT 0,
	first_seen INTEGER NOT NULL,
	last_seen INTEGER NOT NULL,
	PRIMARY KEY (query, search_type)
);
CREATE INDEX IF NOT EXISTS idx_failed_searches_last_seen ON failed_searches(last_seen);
CREATE TABLE IF NOT EXISTS page_views (
	path TEXT NOT NULL,
	source TEXT NOT NULL DEFAULT 'api',
	count INTEGER NOT NULL DEFAULT 0,
	first_seen INTEGER NOT NULL,
	last_seen INTEGER NOT NULL,
	PRIMARY KEY (path, source)
);
CREATE INDEX IF NOT EXISTS idx_page_views_last_seen ON page_views(last_seen);
CREATE INDEX IF NOT EXISTS idx_page_views_path ON page_views(path);
CREATE TABLE IF NOT EXISTS page_view_hours (
	path TEXT NOT NULL,
	source TEXT NOT NULL,
	hour INTEGER NOT NULL,
	count INTEGER NOT NULL DEFAULT 0,
	unique_actors INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (path, source, hour)
);
CREATE INDEX IF NOT EXISTS idx_pvh_hour ON page_view_hours(hour);
CREATE INDEX IF NOT EXISTS idx_pvh_path ON page_view_hours(path);
CREATE TABLE IF NOT EXISTS search_hours (
	query TEXT NOT NULL,
	search_type TEXT NOT NULL,
	hour INTEGER NOT NULL,
	count INTEGER NOT NULL DEFAULT 0,
	had_results INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (query, search_type, hour)
);
CREATE INDEX IF NOT EXISTS idx_sh_hour ON search_hours(hour);
CREATE TABLE IF NOT EXISTS page_view_days (
	path TEXT NOT NULL,
	source TEXT NOT NULL,
	day INTEGER NOT NULL,
	count INTEGER NOT NULL DEFAULT 0,
	unique_actors INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (path, source, day)
);
CREATE INDEX IF NOT EXISTS idx_pvd_day ON page_view_days(day);
CREATE TABLE IF NOT EXISTS content_gap_dismissals (
	query TEXT NOT NULL,
	search_type TEXT NOT NULL,
	dismissed_at INTEGER NOT NULL,
	PRIMARY KEY (query, search_type)
);`
	_, err := s.writeDB.ExecContext(ctx, ddl)
	if err != nil {
		return fmt.Errorf("create schema: %w", err)
	}

	s.writeDB.ExecContext(ctx, `ALTER TABLE file_meta ADD COLUMN tasks TEXT NOT NULL DEFAULT '[]'`)

	s.migrateLinksRelation(ctx)

	// Existing indexes already store the raw qualified target. Index the prefix
	// through the space separator so upgrades need no full document reindex.
	if _, err := s.writeDB.ExecContext(ctx, `CREATE INDEX IF NOT EXISTS idx_links_qualified
  ON links(substr(target, 1, instr(target, '/')), source)
  WHERE relation = '' AND target GLOB 'space:*/*'`); err != nil {
		return err
	}

	// Migrate legacy page_views rows into page_view_hours. Uses last_seen
	// truncated to the hour as the bucket. Idempotent: ON CONFLICT merges.
	s.migratePageViewsToHours(ctx)
	// Migrate legacy failed_searches rows into search_hours.
	s.migrateFailedSearchesToHours(ctx)

	return nil
}

func (s *SQLite) migrateLinksRelation(ctx context.Context) {
	var colCount int
	if err := s.writeDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('links') WHERE name='relation'`).Scan(&colCount); err != nil || colCount > 0 {
		return
	}
	_, _ = s.writeDB.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS links_new (
	source TEXT NOT NULL,
	target TEXT NOT NULL,
	target_lc TEXT NOT NULL,
	relation TEXT NOT NULL DEFAULT '',
	PRIMARY KEY (source, target_lc, relation)
);
INSERT INTO links_new(source, target, target_lc, relation)
SELECT source, target, target_lc, '' FROM links;
DROP TABLE links;
ALTER TABLE links_new RENAME TO links;
CREATE INDEX IF NOT EXISTS idx_links_target_lc ON links(target_lc);
`)
}

func (s *SQLite) migratePageViewsToHours(ctx context.Context) {
	// Check if legacy page_views has any rows not yet migrated.
	var count int
	if err := s.writeDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM page_views`).Scan(&count); err != nil || count == 0 {
		return
	}
	// Check if page_view_hours already has data (migration already happened).
	var hourCount int
	if err := s.writeDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM page_view_hours`).Scan(&hourCount); err == nil && hourCount > 0 {
		return
	}
	_, _ = s.writeDB.ExecContext(ctx, `
INSERT OR IGNORE INTO page_view_hours(path, source, hour, count, unique_actors)
SELECT path, source, last_seen - (last_seen % 3600), count, 0
FROM page_views
`)
}

func (s *SQLite) migrateFailedSearchesToHours(ctx context.Context) {
	var count int
	if err := s.writeDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM failed_searches`).Scan(&count); err != nil || count == 0 {
		return
	}
	var hourCount int
	if err := s.writeDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM search_hours`).Scan(&hourCount); err == nil && hourCount > 0 {
		return
	}
	_, _ = s.writeDB.ExecContext(ctx, `
INSERT OR IGNORE INTO search_hours(query, search_type, hour, count, had_results)
SELECT query, search_type, last_seen - (last_seen % 3600), count, 0
FROM failed_searches
`)
}

// migrateContentless detects a pre-contentless FTS5 docs table and drops it
// so createSchema can recreate it with content=”. The reindex at startup
// will repopulate it.
func (s *SQLite) migrateContentless(ctx context.Context) error {
	var ddl string
	err := s.writeDB.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type='table' AND name='docs'`).Scan(&ddl)
	if err != nil {
		return nil
	}
	if strings.Contains(ddl, "content=") {
		return nil
	}
	log.Printf("kiwifs search: migrating to contentless FTS5, reindexing...")
	if _, err := s.writeDB.ExecContext(ctx, `DROP TABLE IF EXISTS docs`); err != nil {
		return fmt.Errorf("drop old docs: %w", err)
	}
	s.writeDB.ExecContext(ctx, `DROP TABLE IF EXISTS doc_paths`)
	return nil
}

func (s *SQLite) isEmpty(ctx context.Context) (bool, error) {
	var n int
	if err := s.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM doc_paths`).Scan(&n); err != nil {
		return false, fmt.Errorf("count doc_paths: %w", err)
	}
	return n == 0, nil
}

func (s *SQLite) Search(ctx context.Context, query string, limit, offset int, pathPrefix string) ([]Result, error) {
	return s.SearchWithOptions(ctx, query, limit, offset, pathPrefix, SearchOptions{})
}

func (s *SQLite) SearchWithOptions(ctx context.Context, query string, limit, offset int, pathPrefix string, opts SearchOptions) ([]Result, error) {
	q := buildFTS5Query(query)
	if q == "" {
		return nil, nil
	}
	limit = NormalizeLimit(limit)
	offset = NormalizeOffset(offset)
	recencyWeight := normalizeRecencyWeight(opts.RecencyWeight)

	sqlQ := `SELECT dp.path, bm25(docs) AS score, COALESCE(fm.updated_at, '') AS updated_at
FROM docs
INNER JOIN doc_paths dp ON dp.rowid = docs.rowid
LEFT JOIN file_meta fm ON fm.path = dp.path
WHERE docs MATCH ?`
	args := []any{q}
	if pathPrefix != "" {
		sqlQ += ` AND dp.path LIKE ? ESCAPE '\'`
		args = append(args, LikePrefix(pathPrefix))
	}
	for _, prefix := range opts.ExcludePrefixes {
		if prefix == "" {
			continue
		}
		// ESCAPE so a literal % or _ in a held-out path stays literal.
		sqlQ += ` AND dp.path NOT LIKE ? ESCAPE '\'`
		args = append(args, escapeLikePrefix(prefix)+"%")
	}
	if opts.Scope != "" {
		sqlQ += ` AND EXISTS (
			SELECT 1 FROM file_meta fm_scope
			WHERE fm_scope.path = dp.path
			  AND json_extract(fm_scope.frontmatter, '$.scope') = ?
		)`
		args = append(args, opts.Scope)
	}
	if !opts.IncludeSuperseded {
		sqlQ += ` AND COALESCE(LOWER(json_extract(fm.frontmatter, '$.memory_status')), '') != 'superseded'`
	}
	sqlQ += ` ORDER BY bm25(docs)`
	if recencyWeight == 0 {
		sqlQ += ` LIMIT ? OFFSET ?`
		args = append(args, limit, offset)
	}

	queryTerms := strings.Fields(strings.ToLower(query))

	rows, err := s.readDB.QueryContext(ctx, sqlQ, args...)
	if err != nil {
		fallback := phraseFallback(query)
		if fallback == "" || fallback == q {
			return nil, fmt.Errorf("search: %w", err)
		}
		args[0] = fallback
		rows, err = s.readDB.QueryContext(ctx, sqlQ, args...)
		if err != nil {
			return nil, fmt.Errorf("search (fallback): %w", err)
		}
	}
	defer rows.Close()

	var ranked []sqliteSearchRow
	for rows.Next() {
		var path string
		var score float64
		var updatedRaw string
		if err := rows.Scan(&path, &score, &updatedRaw); err != nil {
			return nil, err
		}
		row := sqliteSearchRow{path: path, score: -score}
		if updatedRaw != "" {
			if updatedAt, perr := time.Parse(time.RFC3339, updatedRaw); perr == nil {
				row.updatedAt = updatedAt
				row.hasUpdatedAt = true
			}
		}
		ranked = append(ranked, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if recencyWeight > 0 {
		applyRecencyWeight(ranked, recencyWeight)
		ranked = paginateSearchRows(ranked, offset, limit)
	}
	return s.searchRowsToResults(ctx, ranked, queryTerms), nil
}

type sqliteSearchRow struct {
	path         string
	score        float64
	updatedAt    time.Time
	hasUpdatedAt bool
}

func normalizeRecencyWeight(weight float64) float64 {
	if weight < 0 {
		return 0
	}
	if weight > 1 {
		return 1
	}
	return weight
}

func applyRecencyWeight(rows []sqliteSearchRow, weight float64) {
	if len(rows) == 0 || weight <= 0 {
		return
	}

	var minUpdated, maxUpdated time.Time
	haveUpdated := false
	for _, row := range rows {
		if !row.hasUpdatedAt {
			continue
		}
		if !haveUpdated || row.updatedAt.Before(minUpdated) {
			minUpdated = row.updatedAt
		}
		if !haveUpdated || row.updatedAt.After(maxUpdated) {
			maxUpdated = row.updatedAt
		}
		haveUpdated = true
	}

	for i := range rows {
		recencyScore := 0.0
		if rows[i].hasUpdatedAt {
			if maxUpdated.Equal(minUpdated) {
				recencyScore = 1
			} else {
				recencyScore = rows[i].updatedAt.Sub(minUpdated).Seconds() / maxUpdated.Sub(minUpdated).Seconds()
			}
		}
		rows[i].score = (1-weight)*rows[i].score + weight*recencyScore
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i].score > rows[j].score
	})
}

func paginateSearchRows(rows []sqliteSearchRow, offset, limit int) []sqliteSearchRow {
	if offset >= len(rows) {
		return nil
	}
	end := offset + limit
	if end > len(rows) {
		end = len(rows)
	}
	return rows[offset:end]
}

func (s *SQLite) searchRowsToResults(ctx context.Context, rows []sqliteSearchRow, queryTerms []string) []Result {
	results := make([]Result, 0, len(rows))
	for _, row := range rows {
		snip := ""
		if content, rerr := s.store.Read(ctx, row.path); rerr == nil {
			snip = generateSnippet(content, queryTerms, 160)
		}
		results = append(results, Result{
			Path:    row.path,
			Score:   row.score,
			Snippet: snip,
			Matches: []Match{{Line: 0, Text: snip}},
		})
	}
	return results
}

func (s *SQLite) RecordFailedSearch(ctx context.Context, query, searchType string) error {
	return s.RecordSearch(ctx, query, searchType, false)
}

// RecordSearch records a search event (both successful and failed) into the
// legacy failed_searches table (for failed only) and the time-bucketed
// search_hours table (for all searches).
func (s *SQLite) RecordSearch(ctx context.Context, query, searchType string, hadResults bool) error {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	searchType = strings.TrimSpace(searchType)
	if searchType == "" {
		searchType = "search"
	}
	now := time.Now().Unix()
	hour := now - now%3600

	// Legacy table: only record failures (backward compat).
	if !hadResults {
		_, err := s.writeDB.ExecContext(ctx, `
INSERT INTO failed_searches(query, search_type, count, first_seen, last_seen)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(query, search_type) DO UPDATE SET
	count = count + 1,
	last_seen = excluded.last_seen
`, query, searchType, now, now)
		if err != nil {
			return fmt.Errorf("record failed search (legacy): %w", err)
		}
	}

	// Time-bucketed table: record all searches with had_results flag.
	hadResultsInt := 0
	if hadResults {
		hadResultsInt = 1
	}
	_, err := s.writeDB.ExecContext(ctx, `
INSERT INTO search_hours(query, search_type, hour, count, had_results)
VALUES (?, ?, ?, 1, ?)
ON CONFLICT(query, search_type, hour) DO UPDATE SET
	count = count + 1
`, query, searchType, hour, hadResultsInt)
	if err != nil {
		return fmt.Errorf("record search (hourly): %w", err)
	}
	return nil
}

func (s *SQLite) FailedSearches(ctx context.Context, limit int, since int64) ([]FailedSearchStat, error) {
	limit = NormalizeLimit(limit)

	sqlQ := `SELECT query, search_type, count, first_seen, last_seen FROM failed_searches`
	args := []any{}
	if since > 0 {
		sqlQ += ` WHERE last_seen >= ?`
		args = append(args, since)
	}
	sqlQ += ` ORDER BY count DESC, last_seen DESC, query ASC LIMIT ?`
	args = append(args, limit)

	rows, err := s.readDB.QueryContext(ctx, sqlQ, args...)
	if err != nil {
		return nil, fmt.Errorf("query failed searches: %w", err)
	}
	defer rows.Close()

	var stats []FailedSearchStat
	for rows.Next() {
		var stat FailedSearchStat
		if err := rows.Scan(&stat.Query, &stat.SearchType, &stat.Count, &stat.FirstSeen, &stat.LastSeen); err != nil {
			return nil, err
		}
		stats = append(stats, stat)
	}
	return stats, rows.Err()
}

func (s *SQLite) RecordPageView(ctx context.Context, path, source string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = "api"
	}
	now := time.Now().Unix()
	hour := now - now%3600

	// Write to legacy table (backward compat with old /analytics endpoint).
	_, err := s.writeDB.ExecContext(ctx, `
INSERT INTO page_views(path, source, count, first_seen, last_seen)
VALUES (?, ?, 1, ?, ?)
ON CONFLICT(path, source) DO UPDATE SET
	count = count + 1,
	last_seen = excluded.last_seen
`, path, source, now, now)
	if err != nil {
		return fmt.Errorf("record page view (legacy): %w", err)
	}

	// Write to time-bucketed table.
	_, err = s.writeDB.ExecContext(ctx, `
INSERT INTO page_view_hours(path, source, hour, count, unique_actors)
VALUES (?, ?, ?, 1, 0)
ON CONFLICT(path, source, hour) DO UPDATE SET
	count = count + 1
`, path, source, hour)
	if err != nil {
		return fmt.Errorf("record page view (hourly): %w", err)
	}
	return nil
}

// PageViewTotal returns the sum of view counts, optionally scoped to a path prefix.
func (s *SQLite) PageViewTotal(ctx context.Context, pathPrefix string, since int64) (int, error) {
	sqlQ := `SELECT COALESCE(SUM(count), 0) FROM page_views`
	args := []any{}
	where := []string{}
	if pathPrefix != "" {
		where = append(where, `path LIKE ? ESCAPE '\'`)
		args = append(args, LikePrefix(pathPrefix))
	}
	if since > 0 {
		where = append(where, `last_seen >= ?`)
		args = append(args, since)
	}
	if len(where) > 0 {
		sqlQ += ` WHERE ` + strings.Join(where, ` AND `)
	}
	var total int
	err := s.readDB.QueryRowContext(ctx, sqlQ, args...).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("page view total: %w", err)
	}
	return total, nil
}

func (s *SQLite) PageViews(ctx context.Context, limit int, path string, since int64) ([]PageViewStat, error) {
	limit = NormalizeLimit(limit)

	sqlQ := `SELECT path, SUM(count) AS views, MIN(first_seen), MAX(last_seen) FROM page_views`
	args := []any{}
	where := []string{}
	if path != "" {
		where = append(where, `path = ?`)
		args = append(args, path)
	}
	if since > 0 {
		where = append(where, `last_seen >= ?`)
		args = append(args, since)
	}
	if len(where) > 0 {
		sqlQ += ` WHERE ` + strings.Join(where, ` AND `)
	}
	sqlQ += ` GROUP BY path ORDER BY views DESC, last_seen DESC, path ASC LIMIT ?`
	args = append(args, limit)

	rows, err := s.readDB.QueryContext(ctx, sqlQ, args...)
	if err != nil {
		return nil, fmt.Errorf("query page views: %w", err)
	}
	defer rows.Close()

	var stats []PageViewStat
	for rows.Next() {
		var stat PageViewStat
		if err := rows.Scan(&stat.Path, &stat.Count, &stat.FirstSeen, &stat.LastSeen); err != nil {
			return nil, err
		}
		stats = append(stats, stat)
	}
	return stats, rows.Err()
}

func generateSnippet(content []byte, queryTerms []string, maxLen int) string {
	lines := strings.Split(searchableText(string(content)), "\n")

	// Score each line by number of distinct query terms it contains,
	// skipping frontmatter, headings, and very short lines.
	inFrontmatter := false
	bestScore := 0
	bestIdx := -1
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if i == 0 && trimmed == "---" {
			inFrontmatter = true
			continue
		}
		if inFrontmatter {
			if trimmed == "---" {
				inFrontmatter = false
			}
			continue
		}
		if strings.HasPrefix(trimmed, "#") || len(trimmed) < 20 {
			continue
		}
		lower := strings.ToLower(trimmed)
		score := 0
		for _, term := range queryTerms {
			clean := strings.Trim(term, `"`)
			if clean != "" && strings.Contains(lower, clean) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}

	if bestIdx < 0 {
		// Fallback: first non-empty, non-heading body line
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed != "" && !strings.HasPrefix(trimmed, "#") && !strings.HasPrefix(trimmed, "---") && len(trimmed) > 10 {
				if len(trimmed) > maxLen {
					return trimmed[:maxLen] + "…"
				}
				return trimmed
			}
		}
		return ""
	}

	// Build a paragraph around the best line (±2 lines of context)
	start := bestIdx
	end := bestIdx
	for start > 0 && strings.TrimSpace(lines[start-1]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[start-1]), "#") {
		start--
		if bestIdx-start >= 2 {
			break
		}
	}
	for end < len(lines)-1 && strings.TrimSpace(lines[end+1]) != "" && !strings.HasPrefix(strings.TrimSpace(lines[end+1]), "#") {
		end++
		if end-bestIdx >= 2 {
			break
		}
	}

	var para strings.Builder
	for i := start; i <= end; i++ {
		trimmed := strings.TrimSpace(lines[i])
		if para.Len() > 0 {
			para.WriteByte(' ')
		}
		para.WriteString(trimmed)
		if para.Len() >= maxLen {
			break
		}
	}

	result := para.String()
	if len(result) > maxLen {
		result = result[:maxLen]
		if idx := strings.LastIndex(result, " "); idx > maxLen/2 {
			result = result[:idx]
		}
		result += "…"
	}

	// Highlight query terms
	for _, term := range queryTerms {
		clean := strings.Trim(term, `"`)
		if clean == "" {
			continue
		}
		lower := strings.ToLower(result)
		idx := strings.Index(lower, clean)
		if idx >= 0 {
			matched := result[idx : idx+len(clean)]
			result = result[:idx] + "<mark>" + matched + "</mark>" + result[idx+len(clean):]
		}
	}
	return result
}

// searchableText is what FTS stores for a page.
//
// Quiz answers are redacted so they never surface in a snippet, and widget
// fences are reduced to their captions and step notes: a body of
// `activeIndices` and `cellColors` keys is coordinates, and leaving it in
// skewed BM25 against every page that draws a picture.
func searchableText(content string) string {
	return markdown.RedactQuiz(markdown.IndexableContent(content))
}

func (s *SQLite) Index(ctx context.Context, path string, content []byte) error {
	if !storage.IsKnowledgeFile(path) {
		return nil
	}
	rowid := pathRowID(path)
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO doc_paths(rowid, path) VALUES (?, ?)`,
		rowid, path); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO docs(rowid, path, content) VALUES (?, ?, ?)`,
		rowid, path, searchableText(string(content))); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *SQLite) IndexBatch(ctx context.Context, files []IndexEntry) error {
	if len(files) == 0 {
		return nil
	}
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	docStmt, err := tx.PrepareContext(ctx, `INSERT INTO docs(rowid, path, content) VALUES (?, ?, ?)`)
	if err != nil {
		return err
	}
	defer docStmt.Close()
	pathStmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO doc_paths(rowid, path) VALUES (?, ?)`)
	if err != nil {
		return err
	}
	defer pathStmt.Close()
	for _, f := range files {
		if !storage.IsKnowledgeFile(f.Path) {
			continue
		}
		rid := pathRowID(f.Path)
		if _, err := pathStmt.ExecContext(ctx, rid, f.Path); err != nil {
			return fmt.Errorf("index batch doc_path %s: %w", f.Path, err)
		}
		if _, err := docStmt.ExecContext(ctx, rid, f.Path, searchableText(string(f.Content))); err != nil {
			return fmt.Errorf("index batch doc %s: %w", f.Path, err)
		}
	}
	return tx.Commit()
}

func (s *SQLite) Remove(ctx context.Context, path string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM doc_paths WHERE path = ?`, path)
	return err
}

// RemoveAll drops every index entry for a path in a single transaction so
// the FTS row, link edges, and frontmatter record are either all present or
// all gone — partial state after a mid-delete error left the indices
// drifting previously.
func (s *SQLite) RemoveAll(ctx context.Context, path string) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM doc_paths WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM links WHERE source = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_meta WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_records WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provenance WHERE path = ?`, path); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *SQLite) Reindex(ctx context.Context) (int, error) {
	return s.reindexLocked(ctx)
}

func (s *SQLite) Resync(ctx context.Context) (added, removed int, err error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT path FROM doc_paths`)
	if err != nil {
		return 0, 0, fmt.Errorf("list indexed: %w", err)
	}
	indexed := make(map[string]struct{})
	for rows.Next() {
		var p string
		if serr := rows.Scan(&p); serr != nil {
			rows.Close()
			return 0, 0, serr
		}
		indexed[p] = struct{}{}
	}
	rows.Close()
	if rerr := rows.Err(); rerr != nil {
		return 0, 0, rerr
	}

	onDisk := make(map[string]struct{})
	walkErr := storage.Walk(ctx, s.store, "/", func(e storage.Entry) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		onDisk[e.Path] = struct{}{}
		if _, ok := indexed[e.Path]; ok {
			return nil
		}
		content, rerr := s.store.Read(ctx, e.Path)
		if rerr != nil {
			return nil
		}
		if ierr := s.Index(ctx, e.Path, content); ierr != nil {
			log.Printf("kiwifs search: resync index %s: %v", e.Path, ierr)
			return nil
		}
		added++
		return nil
	})
	if walkErr != nil {
		return added, 0, walkErr
	}
	for p := range indexed {
		if _, ok := onDisk[p]; ok {
			continue
		}
		if rerr := s.Remove(ctx, p); rerr != nil {
			log.Printf("kiwifs search: resync remove %s: %v", p, rerr)
			continue
		}
		removed++
	}
	return added, removed, nil
}

func (s *SQLite) ReadDB() *sql.DB  { return s.readDB }
func (s *SQLite) WriteDB() *sql.DB { return s.writeDB }

func (s *SQLite) Close() error {
	// Close the read pool first so any in-flight reader returns before the
	// underlying file is released. A reversed order can leave a reader
	// holding a shared lock against a DB that's already been closed.
	rerr := s.readDB.Close()
	werr := s.writeDB.Close()
	if werr != nil {
		return werr
	}
	return rerr
}

// IndexLinks replaces every link row emitted by `source`. Atomic: either all
// old rows for this source are gone and all new rows are in, or neither.
// Wiki links use an empty relation; typed frontmatter fields are indexed
// separately via indexTypedFields during IndexMeta.
func (s *SQLite) IndexLinks(ctx context.Context, source string, targets []string) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM links WHERE source = ? AND relation = ''`, source); err != nil {
		return err
	}
	if len(targets) > 0 {
		stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO links(source, target, target_lc, relation) VALUES (?, ?, ?, '')`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, t := range links.Unique(targets) {
			if _, err := stmt.ExecContext(ctx, source, t, links.IndexKey(t)); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *SQLite) indexTypedFields(ctx context.Context, source string, fm map[string]any) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Clear every typed (non-wiki) link for this source before re-inserting.
	// Per-field deletes alone leave stale edges when a field drops out of
	// [links] typed_fields or when frontmatter no longer sets the field.
	if _, err := tx.ExecContext(ctx, `DELETE FROM links WHERE source = ? AND relation != ''`, source); err != nil {
		return err
	}
	if len(s.typedLinkFields) == 0 {
		return tx.Commit()
	}

	stmt, err := tx.PrepareContext(ctx, `INSERT OR IGNORE INTO links(source, target, target_lc, relation) VALUES (?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, field := range s.typedLinkFields {
		for _, t := range links.Unique(links.ExtractTypedField(fm, field)) {
			if _, err := stmt.ExecContext(ctx, source, t, strings.ToLower(t), field); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (s *SQLite) RemoveLinks(ctx context.Context, source string) error {
	_, err := s.writeDB.ExecContext(ctx, `DELETE FROM links WHERE source = ?`, source)
	return err
}

// IndexMeta upserts a file's frontmatter into the file_meta table so
// structured queries (status = "published", derived-from[*].id = "run-249",
// …) can hit a JSON column instead of re-parsing every document.
// Non-markdown files are skipped — they never carry frontmatter.
func (s *SQLite) IndexMeta(ctx context.Context, path string, content []byte) error {
	if !storage.IsKnowledgeFile(path) {
		return nil
	}
	parsed, err := markdown.Parse(content)
	if err != nil {
		return fmt.Errorf("parse markdown: %w", err)
	}
	fm := parsed.Frontmatter
	if fm == nil {
		fm = map[string]any{}
	}
	if params := markdown.ExtractTemplateParameters(string(markdown.BodyAfterFrontmatter(content))); len(params) > 0 {
		fm["parameters"] = params
	}
	if s.computedFields {
		body := []byte(markdown.BodyAfterFrontmatter(content))
		fm["_word_count"] = len(strings.Fields(string(body)))
		fm["_link_count"] = len(links.Extract(content))
		fm["_heading_count"] = len(parsed.Headings)
		fm["_has_frontmatter"] = len(parsed.Frontmatter) > 0

		forms := links.TargetForms(path)
		if len(forms) > 0 {
			args := make([]any, len(forms))
			for i, f := range forms {
				args[i] = strings.ToLower(f)
			}
			var blCount int
			_ = s.readDB.QueryRowContext(ctx,
				fmt.Sprintf(`SELECT COUNT(DISTINCT source) FROM links WHERE target_lc IN (%s)`,
					placeholders(len(forms))),
				args...,
			).Scan(&blCount)
			fm["_backlink_count"] = blCount
		}
	}
	if s.computedFields {
		daysSinceUpdate := 0.0
		var existingUpdatedAt string
		err := s.readDB.QueryRowContext(ctx,
			`SELECT updated_at FROM file_meta WHERE path = ?`, path,
		).Scan(&existingUpdatedAt)
		if err == nil && existingUpdatedAt != "" {
			if t, perr := time.Parse(time.RFC3339, existingUpdatedAt); perr == nil {
				daysSinceUpdate = time.Since(t).Hours() / 24
			}
		}
		fm["_quality_score"] = QualityScore(fm, daysSinceUpdate)
	}
	if blockedBy, ok := fm["blocked-by"].([]any); ok && len(blockedBy) > 0 {
		blocked := false
		for _, b := range blockedBy {
			if bPath, ok := b.(string); ok {
				var blockerStatus string
				row := s.readDB.QueryRowContext(ctx,
					`SELECT json_extract(frontmatter, '$.status') FROM file_meta WHERE path = ?`, bPath)
				if row.Scan(&blockerStatus) == nil && blockerStatus != "done" && blockerStatus != "cancelled" {
					blocked = true
					break
				}
			}
		}
		fm["_blocked"] = blocked
	} else {
		fm["_blocked"] = false
	}

	for key, expr := range s.customComputedFields {
		if v := EvalComputedField(expr, fm); v != nil {
			fm[key] = v
		}
	}
	encodable := toJSONSafe(fm)
	payload, err := json.Marshal(encodable)
	if err != nil {
		return fmt.Errorf("marshal frontmatter: %w", err)
	}

	tasks := markdown.Tasks(content)
	tasksPayload := "[]"
	if len(tasks) > 0 {
		tb, err := json.Marshal(tasks)
		if err == nil {
			tasksPayload = string(tb)
		}
	}

	if err := s.indexTypedFields(ctx, path, fm); err != nil {
		return err
	}

	if _, err := s.writeDB.ExecContext(ctx,
		`INSERT OR REPLACE INTO file_meta(path, frontmatter, tasks, updated_at) VALUES (?, ?, ?, ?)`,
		path, string(payload), tasksPayload, time.Now().UTC().Format(time.RFC3339),
	); err != nil {
		return err
	}

	if err := s.indexDataBlocks(ctx, path, content); err != nil {
		return err
	}
	return s.indexClaims(ctx, path, content)
}

// indexClaims refreshes the provenance rows for a page from its `claim`
// directives, with the same replace-the-whole-page semantics as
// indexDataBlocks so a rewrite that removes a claim leaves no stale row.
//
// A malformed attribute (a non-numeric confidence) is logged and the claim is
// still indexed with a null confidence — see markdown.ExtractClaims. Only
// database errors propagate.
func (s *SQLite) indexClaims(ctx context.Context, path string, content []byte) error {
	claims, parseErr := markdown.ExtractClaims(content)
	if parseErr != nil {
		log.Printf("kiwifs search: %s: %v", path, parseErr)
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM provenance WHERE path = ?`, path); err != nil {
		return fmt.Errorf("clear provenance %s: %w", path, err)
	}
	if len(claims) == 0 {
		return tx.Commit()
	}

	stmt, err := tx.PrepareContext(ctx,
		`INSERT OR REPLACE INTO provenance(path, block_index, kind, record_index, json) VALUES (?, 0, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, c := range claims {
		payload, jerr := json.Marshal(toJSONSafe(c.Record()))
		if jerr != nil {
			log.Printf("kiwifs search: %s: claim %d: %v", path, c.Index, jerr)
			continue
		}
		if _, err := stmt.ExecContext(ctx, path, c.Evidence, c.Index, string(payload)); err != nil {
			return fmt.Errorf("insert provenance %s[%d]: %w", path, c.Index, err)
		}
	}
	return tx.Commit()
}

// indexDataBlocks refreshes the page_records rows for a page from its
// ```kiwi-data fences. The whole page's records are replaced, so a rewrite
// that drops records leaves no stale rows behind.
//
// A block that fails to parse is logged and skipped: an authoring mistake in
// one fence must not fail the write or evict the page's other records. Only
// database errors propagate.
func (s *SQLite) indexDataBlocks(ctx context.Context, path string, content []byte) error {
	blocks, parseErr := markdown.ExtractDataBlocks(content)
	if parseErr != nil {
		log.Printf("kiwifs search: %s: %v", path, parseErr)
	}

	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM page_records WHERE path = ?`, path); err != nil {
		return fmt.Errorf("clear page_records %s: %w", path, err)
	}
	if len(blocks) == 0 {
		return tx.Commit()
	}

	stmt, err := tx.PrepareContext(ctx,
		`INSERT OR REPLACE INTO page_records(path, block_index, kind, record_index, json) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, b := range blocks {
		for i, rec := range b.Records {
			payload, jerr := json.Marshal(toJSONSafe(rec))
			if jerr != nil {
				log.Printf("kiwifs search: %s: kiwi-data block %d record %d: %v", path, b.Index, i, jerr)
				continue
			}
			if _, err := stmt.ExecContext(ctx, path, b.Index, b.Kind, i, string(payload)); err != nil {
				return fmt.Errorf("insert page_record %s[%d][%d]: %w", path, b.Index, i, err)
			}
		}
	}
	return tx.Commit()
}

// RemoveMeta drops the file_meta and page_records rows for a path — called
// from the pipeline's delete fan-out so queries don't keep returning stale
// metadata.
func (s *SQLite) RemoveMeta(ctx context.Context, path string) error {
	tx, err := s.writeDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_meta WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_records WHERE path = ?`, path); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM provenance WHERE path = ?`, path); err != nil {
		return err
	}
	return tx.Commit()
}

// MaxFrontmatterIntInDirectory returns the highest integer stored in field
// across file_meta rows whose path starts with pathPrefix (e.g. "decisions/").
func (s *SQLite) MaxFrontmatterIntInDirectory(ctx context.Context, pathPrefix, field string) (int, error) {
	pathPrefix = normalizeMetaPathPrefix(pathPrefix)
	if pathPrefix == "" {
		return 0, fmt.Errorf("path prefix is required")
	}
	jsonPath := "$." + strings.TrimPrefix(strings.TrimSpace(field), "$.")
	if !validMetaField(jsonPath) {
		return 0, fmt.Errorf("invalid frontmatter field %q", field)
	}
	var max sql.NullInt64
	err := s.readDB.QueryRowContext(ctx, `
SELECT MAX(CAST(json_extract(frontmatter, ?) AS INTEGER))
FROM file_meta
WHERE path LIKE ? ESCAPE '\'`,
		jsonPath, escapeLikePrefix(pathPrefix)+"%",
	).Scan(&max)
	if err != nil {
		return 0, fmt.Errorf("max frontmatter %q in %q: %w", field, pathPrefix, err)
	}
	if !max.Valid {
		return 0, nil
	}
	return int(max.Int64), nil
}

func normalizeMetaPathPrefix(prefix string) string {
	prefix = filepath.ToSlash(strings.TrimSpace(prefix))
	prefix = strings.TrimPrefix(prefix, "/")
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix
}

// LikePrefix turns a path prefix into a pattern for `LIKE ? ESCAPE '\'`
// that matches it literally: a folder named "team_a" must not match
// "teamXa", nor "50%" match "500".
func LikePrefix(prefix string) string {
	return escapeLikePrefix(prefix) + "%"
}

func escapeLikePrefix(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// MetaFilter is one predicate against a frontmatter JSON path. Field must be
// a JSON-path starting with "$.", and Op must be one of the values validated
// by validMetaOp — these restrictions let QueryMeta build safe SQL without
// trusting the caller.
type MetaFilter struct {
	Field string // e.g. "$.status" or "$.derived-from[*].id"
	Op    string // "=", "!=", "LIKE", ">", ">=", "<", "<="
	Value string
}

// MetaResult is one row returned by QueryMeta.
type MetaResult struct {
	Path        string         `json:"path"`
	Frontmatter map[string]any `json:"frontmatter"`
}

// validMetaOp is the allowlist of SQL operators that can be spliced into
// QueryMeta's generated SQL. Anything outside this set is rejected so the
// caller can't smuggle `;` or subqueries through the Op field.
var validMetaOp = map[string]bool{
	"=":  true,
	"!=": true,
	"<>": true,
	"<":  true,
	"<=": true,
	">":  true,
	">=": true,
}

// validMetaOpCI contains case-insensitive operators (LIKE/NOT LIKE) that we
// normalise to upper case before emitting.
var validMetaOpCI = map[string]string{
	"like":     "LIKE",
	"not like": "NOT LIKE",
}

// normaliseMetaOp returns the canonical SQL form of op, or ("", false) if
// op isn't one of the allowed operators. This is the only place operator
// text crosses from caller input into the generated SQL.
func normaliseMetaOp(op string) (string, bool) {
	if validMetaOp[op] {
		return op, true
	}
	if out, ok := validMetaOpCI[strings.ToLower(op)]; ok {
		return out, true
	}
	return "", false
}

// validMetaField checks that a caller-supplied JSON path looks like one
// `json_extract` or `json_each` can consume — we only allow "$." prefixes
// plus the character set ordinary frontmatter keys use. This keeps the SQL
// builder from needing to quote the path: the path itself is still passed
// as a parameter, but we refuse inputs that could confuse the parser or
// look like SQL injection attempts if logs surface them.
func validMetaField(field string) bool {
	if !strings.HasPrefix(field, "$.") {
		return false
	}
	for _, r := range field[2:] {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-' || r == '.' || r == '[' || r == ']' || r == '*':
		default:
			return false
		}
	}
	return true
}

// arrayPathPrefix, if field ends in "[*].<sub>" or "[*]", returns the parent
// path plus the sub-path used inside json_each. For "$.derived-from[*].id"
// it returns ("$.derived-from", "$.id", true). For paths without a [*] it
// returns false.
func arrayPathPrefix(field string) (parent, sub string, ok bool) {
	i := strings.Index(field, "[*]")
	if i < 0 {
		return "", "", false
	}
	parent = field[:i]
	remainder := field[i+3:] // skip "[*]"
	switch {
	case remainder == "":
		sub = "$"
	case strings.HasPrefix(remainder, "."):
		sub = "$" + remainder
	default:
		return "", "", false
	}
	return parent, sub, true
}

// QueryMeta runs a structured query against file_meta. filters are AND-ed;
// sort is an optional JSON path ("$.priority" etc.), order is "asc"/"desc".
// limit ≤ 0 falls back to 50 (maxSearchLimit caps at 200); negative offset
// is treated as zero.
func (s *SQLite) QueryMeta(ctx context.Context, filters []MetaFilter, sort, order string, limit, offset int) ([]MetaResult, error) {
	return s.QueryMetaOr(ctx, filters, nil, sort, order, limit, offset)
}

// QueryMetaOr extends QueryMeta with OR-group support. andFilters are AND-ed,
// orFilters are OR-ed together, and the two groups are AND-ed with each other.
// When filters are empty (both nil), all rows are returned (subject to limit).
func (s *SQLite) QueryMetaOr(ctx context.Context, andFilters, orFilters []MetaFilter, sort, order string, limit, offset int) ([]MetaResult, error) {
	limit = NormalizeLimit(limit)
	offset = NormalizeOffset(offset)

	var (
		conditions []string
		args       []any
	)

	compileFilter := func(i int, f MetaFilter) (string, []any, error) {
		if !validMetaField(f.Field) {
			return "", nil, fmt.Errorf("filter[%d]: invalid field %q (must start with $. and use letters/digits/_-./[*])", i, f.Field)
		}
		op, ok := normaliseMetaOp(f.Op)
		if !ok {
			return "", nil, fmt.Errorf("filter[%d]: invalid op %q", i, f.Op)
		}
		if parent, sub, isArr := arrayPathPrefix(f.Field); isArr {
			if sub == "$" {
				// Bare "[*]" with no sub-field: elements are scalars
				// (e.g. tags: [foo, bar]), so compare j.value directly.
				// json_extract(j.value, '$') errors on bare strings.
				return fmt.Sprintf(
					"EXISTS (SELECT 1 FROM json_each(frontmatter, ?) AS j WHERE j.value %s ?)",
					op,
				), []any{parent, f.Value}, nil
			}
			return fmt.Sprintf(
				"EXISTS (SELECT 1 FROM json_each(frontmatter, ?) AS j WHERE json_extract(j.value, ?) %s ?)",
				op,
			), []any{parent, sub, f.Value}, nil
		}
		return fmt.Sprintf("json_extract(frontmatter, ?) %s ?", op), []any{f.Field, f.Value}, nil
	}

	for i, f := range andFilters {
		clause, fArgs, err := compileFilter(i, f)
		if err != nil {
			return nil, err
		}
		conditions = append(conditions, clause)
		args = append(args, fArgs...)
	}

	if len(orFilters) > 0 {
		var orParts []string
		for i, f := range orFilters {
			clause, fArgs, err := compileFilter(i, f)
			if err != nil {
				return nil, err
			}
			orParts = append(orParts, clause)
			args = append(args, fArgs...)
		}
		conditions = append(conditions, "("+strings.Join(orParts, " OR ")+")")
	}

	sb := strings.Builder{}
	sb.WriteString(`SELECT path, frontmatter FROM file_meta`)
	if len(conditions) > 0 {
		sb.WriteString(" WHERE ")
		sb.WriteString(strings.Join(conditions, " AND "))
	}
	if sort != "" {
		if !validMetaField(sort) {
			return nil, fmt.Errorf("invalid sort field %q", sort)
		}
		dir := "ASC"
		if strings.EqualFold(order, "desc") {
			dir = "DESC"
		}
		sb.WriteString(" ORDER BY json_extract(frontmatter, ?) ")
		sb.WriteString(dir)
		args = append(args, sort)
	} else {
		sb.WriteString(" ORDER BY path ASC")
	}
	sb.WriteString(" LIMIT ? OFFSET ?")
	args = append(args, limit, offset)

	rows, err := s.readDB.QueryContext(ctx, sb.String(), args...)
	if err != nil {
		return nil, fmt.Errorf("query meta: %w", err)
	}
	defer rows.Close()
	return scanMetaRows(rows)
}

// toJSONSafe converts YAML-parsed maps (which can use map[any]any under
// goldmark-meta) into the map[string]any shape encoding/json requires.
// Non-map values are returned as-is; keys that can't be stringified are
// dropped to keep marshalling total instead of erroring halfway through.
func toJSONSafe(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			out[k] = toJSONSafe(val)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			ks, ok := k.(string)
			if !ok {
				ks = fmt.Sprint(k)
			}
			out[ks] = toJSONSafe(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = toJSONSafe(x)
		}
		return out
	default:
		return v
	}
}

// AllEdges dumps the entire links table as raw (source, target) pairs. Used
// by the graph view, which resolves target strings to paths client-side via
// the same fuzzy rules used for in-page wiki-link rendering.
func (s *SQLite) AllEdges(ctx context.Context) ([]links.Edge, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT source, target, relation FROM links ORDER BY source, target, relation`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []links.Edge
	for rows.Next() {
		var src, tgt, rel string
		if err := rows.Scan(&src, &tgt, &rel); err != nil {
			return nil, err
		}
		out = append(out, links.Edge{Source: src, Target: tgt, Relation: rel})
	}
	return out, rows.Err()
}

// SpaceBacklinks finds only exact qualified references. Querying the literal
// space prefix also handles names containing SQL wildcards and old index rows.
func (s *SQLite) SpaceBacklinks(ctx context.Context, space, path string) ([]links.Entry, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT source, target FROM links
 WHERE relation = '' AND target GLOB 'space:*/*'
 AND substr(target, 1, instr(target, '/')) = ? ORDER BY source`, "space:"+space+"/")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []links.Entry
	for rows.Next() {
		var source, raw string
		if err := rows.Scan(&source, &raw); err != nil {
			return nil, err
		}
		t, ok := links.ParseWikiTarget(raw)
		if !ok || t.Space != space || t.MarkdownPath() != path {
			continue
		}
		if n := len(out); n > 0 && out[n-1].Path == source {
			out[n-1].Count++
		} else {
			out = append(out, links.Entry{Path: source, Count: 1})
		}
	}
	return out, rows.Err()
}

// Backlinks returns every source that refers to `target`. It matches two
// ways, unioned:
//
//   - Exact TargetForms (full path, stem, basename, stem-of-basename) — the
//     original behavior, needs no path index and is always applied.
//   - Directory-relative / partial-path links (e.g. [[chapter/note]] written
//     from a sibling chapter, or [[../note]]) that don't appear verbatim in
//     TargetForms. These are prefiltered by path suffix and confirmed with the
//     directory-aware resolver (links.PathIndex) so a link only counts as a
//     backlink of the file it actually resolves to.
//
// The resolver here uses the same algorithm as the UI (see
// internal/links/resolve_link.go), so rendering, backlinks, and the graph
// agree on where a [[link]] points.
//
// Note: the path-suffix prefilter uses a leading-wildcard LIKE, which cannot
// use the target_lc index; for very large link tables this is a full scan.
// Backlinks is not a hot path, so we accept that for now.
func (s *SQLite) Backlinks(ctx context.Context, target string) ([]links.Entry, error) {
	forms := links.TargetForms(target)
	if len(forms) == 0 {
		return nil, nil
	}
	formSet := make(map[string]struct{}, len(forms))
	args := make([]any, 0, len(forms)+2)
	for _, f := range forms {
		lf := strings.ToLower(f)
		formSet[lf] = struct{}{}
		args = append(args, lf)
	}

	// Path-suffix prefilter for partial / relative links whose raw target is
	// not one of the exact forms. Confirmed below via the resolver.
	p := strings.TrimPrefix(target, "/")
	base := p
	if i := strings.LastIndex(p, "/"); i >= 0 {
		base = p[i+1:]
	}
	baseStem := strings.ToLower(strings.TrimSuffix(base, ".md"))
	args = append(args, "%/"+baseStem, "%/"+baseStem+".md")

	q := fmt.Sprintf(
		`SELECT source, target, relation FROM links WHERE target_lc IN (%s) OR target_lc LIKE ? OR target_lc LIKE ?`,
		placeholders(len(forms)),
	)
	// A repaired local link under a literal space: directory starts
	// with / and may end in a heading. Neither is part of the filename.
	if strings.HasPrefix(p, "space:") {
		q += ` OR (relation = '' AND substr(target_lc, 1, instr(target_lc || '#', '#') - 1) IN (?, ?))`
		escaped := "/" + strings.ToLower(p)
		args = append(args, escaped, strings.TrimSuffix(escaped, ".md"))
	}
	rows, err := s.readDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type candidate struct{ source, rawTarget, relation string }
	var candidates []candidate
	needIndex := false
	for rows.Next() {
		var src, tgt, rel string
		if err := rows.Scan(&src, &tgt, &rel); err != nil {
			return nil, err
		}
		if rel == "" {
			local := links.LocalWikiTarget(tgt)
			if local == "" {
				continue
			}
			if strings.HasPrefix(tgt, "/space:") {
				page, _, _ := strings.Cut(local, "#")
				if !strings.EqualFold(strings.TrimSuffix(page, ".md"), strings.TrimSuffix(p, ".md")) {
					continue
				}
				tgt = page
			}
		}
		candidates = append(candidates, candidate{src, tgt, rel})
		if _, exact := formSet[strings.ToLower(tgt)]; !exact {
			needIndex = true
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Build the path index only when a partial/relative candidate needs
	// confirmation, so the common exact-match path stays index-free.
	var idx *links.PathIndex
	if needIndex {
		paths, perr := s.allDocPaths(ctx)
		if perr != nil {
			return nil, perr
		}
		idx = links.BuildPathIndex(paths)
	}

	type key struct{ source, relation string }
	counts := make(map[key]int)
	var order []key
	for _, c := range candidates {
		matched := false
		if _, exact := formSet[strings.ToLower(c.rawTarget)]; exact {
			matched = true
		} else if idx != nil && strings.EqualFold(idx.ResolveLink(c.rawTarget, c.source), target) {
			matched = true
		}
		if !matched {
			continue
		}
		k := key{c.source, c.relation}
		if _, seen := counts[k]; !seen {
			order = append(order, k)
		}
		counts[k]++
	}

	sort.Slice(order, func(i, j int) bool {
		if order[i].source != order[j].source {
			return order[i].source < order[j].source
		}
		return order[i].relation < order[j].relation
	})
	out := make([]links.Entry, 0, len(order))
	for _, k := range order {
		out = append(out, links.Entry{Path: k.source, Count: counts[k], Relation: k.relation})
	}
	return out, nil
}

// allDocPaths returns every indexed file path (from doc_paths). Used to build
// a links.PathIndex for directory-aware backlink resolution.
func (s *SQLite) allDocPaths(ctx context.Context) ([]string, error) {
	rows, err := s.readDB.QueryContext(ctx, `SELECT path FROM doc_paths`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, rows.Err()
}

// FilterByDate returns the subset of paths whose file_meta.updated_at is after
// the given cutoff. Single query against the indexed table — no stat calls.
func (s *SQLite) FilterByDate(ctx context.Context, paths []string, after time.Time) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	cutoff := after.UTC().Format(time.RFC3339)
	args := make([]any, len(paths)+1)
	for i, p := range paths {
		args[i] = p
	}
	args[len(paths)] = cutoff
	q := fmt.Sprintf(
		`SELECT path FROM file_meta WHERE path IN (%s) AND updated_at > ?`,
		placeholders(len(paths)),
	)
	rows, err := s.readDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// FilterByScope returns the subset of paths whose frontmatter scope exactly
// matches scope, preserving the input order.
func (s *SQLite) FilterByScope(ctx context.Context, paths []string, scope string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	if scope == "" {
		return paths, nil
	}
	args := make([]any, 0, len(paths)+1)
	for _, path := range paths {
		args = append(args, path)
	}
	args = append(args, scope)
	rows, err := s.readDB.QueryContext(ctx, fmt.Sprintf(
		`SELECT path FROM file_meta WHERE path IN (%s) AND json_extract(frontmatter, '$.scope') = ?`,
		placeholders(len(paths)),
	), args...)
	if err != nil {
		return nil, fmt.Errorf("filter by scope: %w", err)
	}
	defer rows.Close()

	kept := make(map[string]bool, len(paths))
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return nil, err
		}
		kept[path] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(kept))
	for _, path := range paths {
		if kept[path] {
			out = append(out, path)
		}
	}
	return out, nil
}

// Confidences reads the frontmatter `confidence` of each path in one query.
// Paths with no usable confidence (absent, non-numeric, or outside (0, 1])
// are left out of the map rather than reported as zero, so callers can tell
// "unannotated" from "annotated as uncertain".
func (s *SQLite) Confidences(ctx context.Context, paths []string) (map[string]float64, error) {
	out := make(map[string]float64)
	if len(paths) == 0 {
		return out, nil
	}
	args := make([]any, len(paths))
	for i, p := range paths {
		args[i] = p
	}
	rows, err := s.readDB.QueryContext(ctx, fmt.Sprintf(
		`SELECT path, json_extract(frontmatter, '$.confidence') FROM file_meta
		 WHERE path IN (%s) AND json_extract(frontmatter, '$.confidence') IS NOT NULL`,
		placeholders(len(paths)),
	), args...)
	if err != nil {
		return nil, fmt.Errorf("confidence lookup: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			path string
			raw  any
		)
		if err := rows.Scan(&path, &raw); err != nil {
			return nil, err
		}
		if cv, ok := Confidence(raw); ok {
			out[path] = cv
		}
	}
	return out, rows.Err()
}

// SearchBoosted runs a normal FTS5 search and then applies a *soft*
// trust re-rank: verified / source-of-truth / high-confidence pages get
// nudged up, deprecated pages nudged down, but every BM25 hit stays in
// the result set. This is the default ranker used by the main /search
// endpoint — a silent boost is more useful than a toggle nobody checks.
//
// SearchVerified below does the same lookup but with aggressive
// multipliers so verified/source-of-truth pages dominate the ranking
// while deprecated pages drop near the bottom.
func (s *SQLite) SearchBoosted(ctx context.Context, query string, limit, offset int, pathPrefix string) ([]Result, error) {
	return s.searchTrust(ctx, query, limit, offset, pathPrefix, SearchOptions{}, softTrustBoost)
}

// SearchBoostedWithOptions is SearchBoosted with the SearchWithOptions tuning
// applied to the candidate query. Hybrid retrieval and held-out evaluation
// both need trust boosting *and* prefix exclusion at once; running one without
// the other would measure a ranker nobody uses.
func (s *SQLite) SearchBoostedWithOptions(ctx context.Context, query string, limit, offset int, pathPrefix string, opts SearchOptions) ([]Result, error) {
	return s.searchTrust(ctx, query, limit, offset, pathPrefix, opts, softTrustBoost)
}

// SearchVerified runs a normal FTS5 search and then aggressively re-ranks
// results using hard trust multipliers. Unlike SearchBoosted (soft nudge),
// verified/source-of-truth pages get 2–3x boosts while deprecated pages
// are pushed to 0.1x — effectively burying them. Note: this re-ranks
// the full result set rather than filtering; all BM25 hits are retained.
func (s *SQLite) SearchVerified(ctx context.Context, query string, limit, offset int, pathPrefix string) ([]Result, error) {
	return s.searchTrust(ctx, query, limit, offset, pathPrefix, SearchOptions{}, hardTrustBoost)
}

// searchTrust is the shared re-ranking path for SearchVerified (hard
// multipliers, intended for the "Verified" chip) and SearchBoosted
// (soft multipliers, used as the default sort). The boost callback
// returns the multiplier for a given frontmatter map; the search path
// otherwise uses the same BM25 candidates, frontmatter lookup, and
// paging logic to keep trust-ranked results comparable to the plain
// /search list.
func (s *SQLite) searchTrust(ctx context.Context, query string, limit, offset int, pathPrefix string, opts SearchOptions, boostFn func(map[string]any) float64) ([]Result, error) {
	// Over-fetch so we have enough candidates after re-ranking and slicing.
	fetchLimit := limit * 3
	if fetchLimit < 60 {
		fetchLimit = 60
	}
	results, err := s.SearchWithOptions(ctx, query, fetchLimit, 0, pathPrefix, opts)
	if err != nil {
		return nil, err
	}
	if len(results) == 0 {
		return results, nil
	}

	paths := make([]string, len(results))
	for i, r := range results {
		paths[i] = r.Path
	}

	args := make([]any, len(paths))
	for i, p := range paths {
		args[i] = p
	}
	q := fmt.Sprintf(
		`SELECT path, frontmatter FROM file_meta WHERE path IN (%s)`,
		placeholders(len(paths)),
	)
	rows, err := s.readDB.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("search verified meta lookup: %w", err)
	}
	defer rows.Close()

	fmMap := make(map[string]map[string]any, len(paths))
	for rows.Next() {
		var path, raw string
		if err := rows.Scan(&path, &raw); err != nil {
			return nil, err
		}
		fm := map[string]any{}
		if raw != "" {
			_ = json.Unmarshal([]byte(raw), &fm)
		}
		fmMap[path] = fm
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range results {
		fm := fmMap[results[i].Path]
		boost := boostFn(fm)
		if boost <= 0 {
			boost = 1.0
		}
		results[i].TrustScore = results[i].Score * boost
	}

	sort.Slice(results, func(i, j int) bool {
		return results[i].TrustScore > results[j].TrustScore
	})

	if offset >= len(results) {
		return nil, nil
	}
	results = results[offset:]
	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func hardTrustBoost(fm map[string]any) float64 { return trustBoost(fm, hardCoeffs) }
func softTrustBoost(fm map[string]any) float64 { return trustBoost(fm, softCoeffs) }

// StalePages returns pages that are past their next-review date, or haven't
// been reviewed within staleDays. Excludes deprecated/archived pages.
func (s *SQLite) StalePages(ctx context.Context, staleDays int) ([]MetaResult, error) {
	cutoff := time.Now().UTC().AddDate(0, 0, -staleDays).Format("2006-01-02")
	now := time.Now().UTC().Format("2006-01-02")

	// Pages with an explicit next-review date that has passed.
	const nextReviewQ = `
SELECT path, frontmatter FROM file_meta
WHERE json_extract(frontmatter, '$.next-review') IS NOT NULL
  AND json_extract(frontmatter, '$.next-review') < ?
  AND COALESCE(json_extract(frontmatter, '$.status'), '') NOT IN ('deprecated', 'archived')
ORDER BY json_extract(frontmatter, '$.next-review') ASC`

	// Fallback: pages where reviewed < cutoff and next-review is not set.
	const reviewedFallbackQ = `
SELECT path, frontmatter FROM file_meta
WHERE json_extract(frontmatter, '$.next-review') IS NULL
  AND json_extract(frontmatter, '$.reviewed') IS NOT NULL
  AND json_extract(frontmatter, '$.reviewed') < ?
  AND COALESCE(json_extract(frontmatter, '$.status'), '') NOT IN ('deprecated', 'archived')
ORDER BY json_extract(frontmatter, '$.reviewed') ASC`

	seen := map[string]bool{}
	var out []MetaResult

	for _, qr := range []struct {
		sql string
		arg string
	}{
		{nextReviewQ, now},
		{reviewedFallbackQ, cutoff},
	} {
		rows, err := s.readDB.QueryContext(ctx, qr.sql, qr.arg)
		if err != nil {
			return nil, fmt.Errorf("stale pages: %w", err)
		}
		for rows.Next() {
			var path, raw string
			if err := rows.Scan(&path, &raw); err != nil {
				rows.Close()
				return nil, err
			}
			if seen[path] {
				continue
			}
			seen[path] = true
			fm := map[string]any{}
			if raw != "" {
				_ = json.Unmarshal([]byte(raw), &fm)
			}
			out = append(out, MetaResult{Path: path, Frontmatter: fm})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// FindContradictions looks for pages that share tags/topics with the given
// path but have conflicting trust signals (different status or competing
// source-of-truth claims).
func (s *SQLite) FindContradictions(ctx context.Context, path string) ([]string, error) {
	var raw string
	err := s.readDB.QueryRowContext(ctx,
		`SELECT frontmatter FROM file_meta WHERE path = ?`, path,
	).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		// Page is not in the meta index yet (e.g. no frontmatter, or just
		// written). That's expected — treat it as "nothing to contradict".
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find contradictions: %w", err)
	}
	if raw == "" {
		return nil, nil
	}
	var fm map[string]any
	if err := json.Unmarshal([]byte(raw), &fm); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}

	tags := extractStringSlice(fm, "tags")
	tags = append(tags, extractStringSlice(fm, "topics")...)
	if len(tags) == 0 {
		return nil, nil
	}

	status, _ := fm["status"].(string)
	isSoT := false
	if sot, ok := fm["source-of-truth"]; ok {
		isSoT, _ = sot.(bool)
	}

	args := make([]any, len(tags))
	for i, t := range tags {
		args[i] = strings.ToLower(t)
	}
	ph := placeholders(len(tags))

	q := fmt.Sprintf(`
SELECT DISTINCT fm.path, fm.frontmatter FROM file_meta fm
WHERE fm.path != ?
  AND (
    EXISTS (
      SELECT 1 FROM json_each(fm.frontmatter, '$.tags') jt
      WHERE LOWER(jt.value) IN (%s)
    )
    OR EXISTS (
      SELECT 1 FROM json_each(fm.frontmatter, '$.topics') jt
      WHERE LOWER(jt.value) IN (%s)
    )
  )`,
		ph, ph,
	)

	// args order: tags... tags... path
	// But the query has path first (fm.path != ?), then tags twice.
	// Reorder: path, tags..., tags...
	queryArgs := make([]any, 0, 1+2*len(tags))
	queryArgs = append(queryArgs, path)
	queryArgs = append(queryArgs, args[:len(tags)]...)
	queryArgs = append(queryArgs, args[:len(tags)]...)

	rows, err := s.readDB.QueryContext(ctx, q, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("find contradictions query: %w", err)
	}
	defer rows.Close()

	var contradictions []string
	for rows.Next() {
		var otherPath, otherRaw string
		if err := rows.Scan(&otherPath, &otherRaw); err != nil {
			return nil, err
		}
		var otherFM map[string]any
		if err := json.Unmarshal([]byte(otherRaw), &otherFM); err != nil {
			continue
		}

		otherStatus, _ := otherFM["status"].(string)
		otherSoT := false
		if sot, ok := otherFM["source-of-truth"]; ok {
			otherSoT, _ = sot.(bool)
		}

		conflicting := false
		if status != "" && otherStatus != "" && !strings.EqualFold(status, otherStatus) {
			conflicting = true
		}
		if isSoT && otherSoT {
			conflicting = true
		}
		if conflicting {
			contradictions = append(contradictions, otherPath)
		}
	}
	return contradictions, rows.Err()
}

func extractStringSlice(fm map[string]any, key string) []string {
	val, ok := fm[key]
	if !ok {
		return nil
	}
	switch v := val.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	case string:
		if v != "" {
			return []string{v}
		}
	}
	return nil
}

// reindexBatchSize caps the number of files per reindex transaction. A
// single megabatch holds the write lock for the whole walk — at 10k files
// that's seconds of blocked search. 500 keeps per-batch latency low while
// amortising the commit's fsync cost.
const reindexBatchSize = 500

// reindexLocked drops and rebuilds the search, link, and metadata indices
// from disk. Serialised at the writeDB pool boundary (MaxOpenConns=1) —
// no per-struct mutex needed.
//
// The truncate runs in its own short transaction; the repopulate is split
// into reindexBatchSize-row chunks so concurrent readers (served by readDB
// over the WAL) see progress and aren't stuck behind a multi-second
// megatransaction.
func (s *SQLite) reindexLocked(ctx context.Context) (int, error) {
	// The docs table is a contentless FTS5 virtual table (content=''),
	// which does not support DELETE FROM. Drop and recreate it instead.
	if _, err := s.writeDB.ExecContext(ctx, `DROP TABLE IF EXISTS docs`); err != nil {
		return 0, fmt.Errorf("drop docs: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `
		CREATE VIRTUAL TABLE docs USING fts5(
			path UNINDEXED,
			content,
			content='',
			tokenize = 'porter unicode61 remove_diacritics 1'
		)`); err != nil {
		return 0, fmt.Errorf("recreate docs: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM doc_paths`); err != nil {
		return 0, fmt.Errorf("truncate doc_paths: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM links`); err != nil {
		return 0, fmt.Errorf("truncate links: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM file_meta`); err != nil {
		return 0, fmt.Errorf("truncate file_meta: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM page_records`); err != nil {
		return 0, fmt.Errorf("truncate page_records: %w", err)
	}
	if _, err := s.writeDB.ExecContext(ctx, `DELETE FROM provenance`); err != nil {
		return 0, fmt.Errorf("truncate provenance: %w", err)
	}

	now := time.Now().UTC().Format(time.RFC3339)
	count := 0

	var (
		tx                                                        *sql.Tx
		docStmt, pathStmt, linkStmt, metaStmt, recStmt, claimStmt *sql.Stmt
	)
	openBatch := func() error {
		var perr error
		tx, perr = s.writeDB.BeginTx(ctx, nil)
		if perr != nil {
			return perr
		}
		if docStmt, perr = tx.PrepareContext(ctx, `INSERT INTO docs(rowid, path, content) VALUES (?, ?, ?)`); perr != nil {
			return perr
		}
		if pathStmt, perr = tx.PrepareContext(ctx, `INSERT OR REPLACE INTO doc_paths(rowid, path) VALUES (?, ?)`); perr != nil {
			return perr
		}
		if linkStmt, perr = tx.PrepareContext(ctx, `INSERT OR IGNORE INTO links(source, target, target_lc, relation) VALUES (?, ?, ?, ?)`); perr != nil {
			return perr
		}
		if metaStmt, perr = tx.PrepareContext(ctx, `INSERT OR REPLACE INTO file_meta(path, frontmatter, tasks, updated_at) VALUES (?, ?, ?, ?)`); perr != nil {
			return perr
		}
		if recStmt, perr = tx.PrepareContext(ctx, `INSERT OR REPLACE INTO page_records(path, block_index, kind, record_index, json) VALUES (?, ?, ?, ?, ?)`); perr != nil {
			return perr
		}
		if claimStmt, perr = tx.PrepareContext(ctx, `INSERT OR REPLACE INTO provenance(path, block_index, kind, record_index, json) VALUES (?, 0, ?, ?, ?)`); perr != nil {
			return perr
		}
		return nil
	}
	closeBatch := func() {
		if docStmt != nil {
			docStmt.Close()
			docStmt = nil
		}
		if pathStmt != nil {
			pathStmt.Close()
			pathStmt = nil
		}
		if linkStmt != nil {
			linkStmt.Close()
			linkStmt = nil
		}
		if metaStmt != nil {
			metaStmt.Close()
			metaStmt = nil
		}
		if recStmt != nil {
			recStmt.Close()
			recStmt = nil
		}
		if claimStmt != nil {
			claimStmt.Close()
			claimStmt = nil
		}
	}
	if err := openBatch(); err != nil {
		return 0, err
	}
	// A mid-walk return path (error on exec) needs to leave nothing leaked;
	// rollback is only a no-op if the batch was already committed, so the
	// deferred closure is safe either way.
	defer func() {
		closeBatch()
		if tx != nil {
			tx.Rollback()
		}
	}()

	// Walk via storage.Storage so any future non-local backend plugs in
	// automatically — the previous filepath.WalkDir baked a local-FS
	// assumption directly into the search layer, undoing the "storage-
	// agnostic" claim the Storage interface is supposed to give us.
	walkErr := storage.Walk(ctx, s.store, "/", func(e storage.Entry) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		content, err := s.store.Read(ctx, e.Path)
		if err != nil {
			return nil
		}
		rid := pathRowID(e.Path)
		if _, err := docStmt.ExecContext(ctx, rid, e.Path, searchableText(string(content))); err != nil {
			return fmt.Errorf("insert doc %s: %w", e.Path, err)
		}
		if _, err := pathStmt.ExecContext(ctx, rid, e.Path); err != nil {
			return fmt.Errorf("insert doc_path %s: %w", e.Path, err)
		}
		for _, t := range links.Unique(links.Extract(content)) {
			if _, err := linkStmt.ExecContext(ctx, e.Path, t, links.IndexKey(t), ""); err != nil {
				return fmt.Errorf("insert link %s→%s: %w", e.Path, t, err)
			}
		}
		if parsed, perr := markdown.Parse(content); perr == nil {
			fm := parsed.Frontmatter
			if fm == nil {
				fm = map[string]any{}
			}
			for _, field := range s.typedLinkFields {
				for _, t := range links.Unique(links.ExtractTypedField(fm, field)) {
					if _, err := linkStmt.ExecContext(ctx, e.Path, t, strings.ToLower(t), field); err != nil {
						return fmt.Errorf("insert typed link %s→%s (%s): %w", e.Path, t, field, err)
					}
				}
			}
			if s.computedFields {
				body := []byte(markdown.BodyAfterFrontmatter(content))
				fm["_word_count"] = len(strings.Fields(string(body)))
				fm["_link_count"] = len(links.Extract(content))
				fm["_heading_count"] = len(parsed.Headings)
				fm["_has_frontmatter"] = len(parsed.Frontmatter) > 0
			}
			if s.computedFields {
				fm["_quality_score"] = QualityScore(fm, 0)
			}
			for key, expr := range s.customComputedFields {
				if v := EvalComputedField(expr, fm); v != nil {
					fm[key] = v
				}
			}
			payload, jerr := json.Marshal(toJSONSafe(fm))
			if jerr == nil {
				fileTasks := markdown.Tasks(content)
				tasksJSON := "[]"
				if len(fileTasks) > 0 {
					if tb, terr := json.Marshal(fileTasks); terr == nil {
						tasksJSON = string(tb)
					}
				}
				if _, err := metaStmt.ExecContext(ctx, e.Path, string(payload), tasksJSON, now); err != nil {
					return fmt.Errorf("insert meta %s: %w", e.Path, err)
				}
			}
		}
		if storage.IsKnowledgeFile(e.Path) {
			blocks, berr := markdown.ExtractDataBlocks(content)
			if berr != nil {
				log.Printf("kiwifs search: %s: %v", e.Path, berr)
			}
			for _, b := range blocks {
				for i, rec := range b.Records {
					payload, jerr := json.Marshal(toJSONSafe(rec))
					if jerr != nil {
						continue
					}
					if _, err := recStmt.ExecContext(ctx, e.Path, b.Index, b.Kind, i, string(payload)); err != nil {
						return fmt.Errorf("insert page_record %s: %w", e.Path, err)
					}
				}
			}
			claims, cerr := markdown.ExtractClaims(content)
			if cerr != nil {
				log.Printf("kiwifs search: %s: %v", e.Path, cerr)
			}
			for _, c := range claims {
				payload, jerr := json.Marshal(toJSONSafe(c.Record()))
				if jerr != nil {
					continue
				}
				if _, err := claimStmt.ExecContext(ctx, e.Path, c.Evidence, c.Index, string(payload)); err != nil {
					return fmt.Errorf("insert provenance %s: %w", e.Path, err)
				}
			}
		}
		count++
		if count%reindexBatchSize == 0 {
			closeBatch()
			if cerr := tx.Commit(); cerr != nil {
				tx = nil
				return fmt.Errorf("commit batch: %w", cerr)
			}
			tx = nil
			if oerr := openBatch(); oerr != nil {
				return oerr
			}
		}
		return nil
	})
	if walkErr != nil {
		return 0, walkErr
	}
	closeBatch()
	if tx != nil {
		if err := tx.Commit(); err != nil {
			tx = nil
			return 0, err
		}
		tx = nil
	}

	if s.computedFields {
		if err := s.updateBacklinkCounts(ctx); err != nil {
			log.Printf("kiwifs search: backlink count pass failed: %v", err)
		}
	}

	if err := s.computeBlockedStatus(ctx); err != nil {
		log.Printf("kiwifs search: _blocked computation failed: %v", err)
	}

	return count, nil
}

func (s *SQLite) updateBacklinkCounts(ctx context.Context) error {
	// TargetForms generates up to 4 forms: full path, stem, basename, basename stem.
	// Match all of them so [[alice]] resolves to students/alice.md.
	_, err := s.writeDB.ExecContext(ctx, `
		UPDATE file_meta
		SET frontmatter = json_set(frontmatter, '$._backlink_count',
			(SELECT COUNT(DISTINCT source) FROM links
			 WHERE target_lc = LOWER(file_meta.path)
			    OR target_lc = LOWER(REPLACE(file_meta.path, '.md', ''))
			    OR target_lc = LOWER(REPLACE(file_meta.path, RTRIM(file_meta.path, REPLACE(file_meta.path, '/', '')), ''))
			    OR target_lc = LOWER(REPLACE(REPLACE(file_meta.path, RTRIM(file_meta.path, REPLACE(file_meta.path, '/', '')), ''), '.md', ''))))
	`)
	return err
}

// ComputeBlockedStatus sets _blocked for every file_meta row based on
// whether any of its blocked-by dependencies have a non-terminal status.
// Runs as a post-index SQL pass so all blocker statuses are available.
// Exported so bootstrap can wire it as a PostFlush callback on the async
// indexer, ensuring _blocked is reconciled after every batch regardless of
// the order files were individually indexed.
func (s *SQLite) ComputeBlockedStatus(ctx context.Context) error {
	return s.computeBlockedStatus(ctx)
}

func (s *SQLite) computeBlockedStatus(ctx context.Context) error {
	// Files with a blocked-by array: check if any blocker is non-terminal.
	_, err := s.writeDB.ExecContext(ctx, `
		UPDATE file_meta
		SET frontmatter = json_set(frontmatter, '$._blocked',
			CASE WHEN EXISTS (
				SELECT 1 FROM json_each(json_extract(file_meta.frontmatter, '$.blocked-by')) AS dep
				INNER JOIN file_meta AS blocker ON blocker.path = dep.value
				WHERE json_extract(blocker.frontmatter, '$.status') NOT IN ('done', 'cancelled')
			) THEN json('true') ELSE json('false') END
		)
		WHERE json_type(json_extract(frontmatter, '$.blocked-by')) = 'array'
		  AND json_array_length(json_extract(frontmatter, '$.blocked-by')) > 0
	`)
	if err != nil {
		return fmt.Errorf("compute _blocked (blocked files): %w", err)
	}
	// Files without blocked-by: always unblocked.
	_, err = s.writeDB.ExecContext(ctx, `
		UPDATE file_meta
		SET frontmatter = json_set(frontmatter, '$._blocked', json('false'))
		WHERE json_extract(frontmatter, '$._blocked') IS NULL
	`)
	if err != nil {
		return fmt.Errorf("compute _blocked (unblocked files): %w", err)
	}
	return nil
}

// buildFTS5Query turns a user-supplied search string into a well-formed FTS5
// MATCH expression. If the user is clearly using FTS5 syntax (operators,
// quotes, wildcards, parens), pass it through verbatim. Otherwise, tokenize
// on whitespace and quote each token — this avoids syntax errors on hyphens,
// apostrophes, colons, etc., while giving implicit-AND behaviour.
func buildFTS5Query(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	// Reject bare wildcard — it matches every document and is effectively
	// a full table scan. Also reject queries that are only operators/wildcards.
	stripped := strings.TrimLeft(q, "*? \t")
	if stripped == "" {
		return ""
	}
	if looksLikeFTS5(q) {
		return q
	}
	return phraseFallback(q)
}

// phraseFallback tokenizes on whitespace and returns a space-joined list of
// double-quoted phrases (implicit AND in FTS5).
func phraseFallback(q string) string {
	q = strings.TrimSpace(q)
	if q == "" {
		return ""
	}
	tokens := strings.FieldsFunc(q, func(r rune) bool {
		return unicode.IsSpace(r)
	})
	parts := make([]string, 0, len(tokens))
	for _, t := range tokens {
		t = strings.ReplaceAll(t, `"`, `""`)
		// Strip characters that mean something to FTS5 even inside a phrase
		// (none do — quotes are literal inside a phrase — but strip NULs).
		t = strings.ReplaceAll(t, "\x00", "")
		if t == "" {
			continue
		}
		parts = append(parts, `"`+t+`"`)
	}
	return strings.Join(parts, " ")
}

// looksLikeFTS5 guesses whether the user is intentionally using FTS5 operator
// syntax. If yes we pass the string through; if no we tokenize.
func looksLikeFTS5(q string) bool {
	if strings.ContainsAny(q, `"()*^:`) {
		return true
	}
	// Boolean operators must be UPPERCASE whole words to be operators.
	fields := strings.Fields(q)
	for _, f := range fields {
		switch f {
		case "AND", "OR", "NOT", "NEAR":
			return true
		}
		if strings.HasPrefix(f, "NEAR(") {
			return true
		}
	}
	return false
}
