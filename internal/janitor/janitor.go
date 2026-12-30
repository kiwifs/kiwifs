package janitor

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/links"
	"github.com/kiwifs/kiwifs/internal/markdown"
	"github.com/kiwifs/kiwifs/internal/search"
	"github.com/kiwifs/kiwifs/internal/storage"
)

const DefaultStaleDays = 90

const (
	IssueStale          = "stale"
	IssueOrphan         = "orphan"
	IssueDuplicate      = "duplicate"
	IssueContradiction  = "contradiction"
	IssueMissingOwner   = "missing-owner"
	IssueMissingStatus  = "missing-status"
	IssueEmptyPage      = "empty-page"
	IssueBrokenLink     = "broken-link"
	IssueBrokenAppSrc   = "broken-app-src"
	IssueNoReviewDate   = "no-review-date"
	IssueDecisionFound  = "decision-found"
	IssueExpiredMemory  = "expired-memory"
	IssueExecutionStale = "execution-stale"
)

type Issue struct {
	Kind       string   `json:"kind"`
	Path       string   `json:"path"`
	Message    string   `json:"message"`
	Related    []string `json:"related,omitempty"`
	Suggestion string   `json:"suggestion,omitempty"`
	Severity   string   `json:"severity"`
}

type ScanResult struct {
	Issues    []Issue `json:"issues"`
	Scanned   int     `json:"scanned"`
	Healthy   int     `json:"healthy"`
	Timestamp string  `json:"timestamp"`
}

// Summary renders a compact human-readable report.
func (r *ScanResult) Summary() string {
	if r == nil {
		return "no scan result"
	}
	var b strings.Builder
	if len(r.Issues) == 0 {
		fmt.Fprintf(&b, "kiwifs janitor: clean — %d pages scanned, all healthy\n", r.Scanned)
		return b.String()
	}
	fmt.Fprintf(&b, "kiwifs janitor: %d issue(s) across %d pages (%d healthy)\n", len(r.Issues), r.Scanned, r.Healthy)
	sort.Slice(r.Issues, func(i, j int) bool {
		if r.Issues[i].Severity != r.Issues[j].Severity {
			return severityRank(r.Issues[i].Severity) > severityRank(r.Issues[j].Severity)
		}
		if r.Issues[i].Kind != r.Issues[j].Kind {
			return r.Issues[i].Kind < r.Issues[j].Kind
		}
		return r.Issues[i].Path < r.Issues[j].Path
	})
	for _, is := range r.Issues {
		fmt.Fprintf(&b, "  [%s] %-16s %s — %s\n", is.Severity, is.Kind, is.Path, is.Message)
		if is.Suggestion != "" {
			fmt.Fprintf(&b, "         suggestion: %s\n", is.Suggestion)
		}
	}
	return b.String()
}

func severityRank(s string) int {
	switch s {
	case "error":
		return 3
	case "warning":
		return 2
	default:
		return 1
	}
}

// HasErrors reports whether any issue has error severity.
func (r *ScanResult) HasErrors() bool {
	for _, is := range r.Issues {
		if is.Severity == "error" {
			return true
		}
	}
	return false
}

// HasWarnings reports whether any issue has warning severity.
func (r *ScanResult) HasWarnings() bool {
	for _, is := range r.Issues {
		if is.Severity == "warning" {
			return true
		}
	}
	return false
}

// ExecutionStalenessRule flags files under directory when a date field is stale
// or when configured frontmatter values match (e.g. last_outcome = failure).
type ExecutionStalenessRule struct {
	Directory  string
	DateField  string
	MaxAgeDays int
	FlagValues map[string]string
}

func (r ExecutionStalenessRule) Enabled() bool {
	return strings.TrimSpace(r.Directory) != ""
}

type Scanner struct {
	view               links.View
	root               string
	store              storage.Storage
	searcher           search.Searcher
	staleDays          int
	executionStaleness *ExecutionStalenessRule
	externalLinks      *ExternalLinkOptions
}

type Option func(*Scanner)

// WithLinkView enables cross-space checks for a particular reader.
// Without a registry, a scan only checks links within its own space.
func WithLinkView(view links.View) Option {
	return func(s *Scanner) { s.view = view }
}

func WithExecutionStaleness(rule ExecutionStalenessRule) Option {
	return func(s *Scanner) {
		if rule.Enabled() {
			cp := rule
			s.executionStaleness = &cp
		}
	}
}

// OptionFromExecutionStaleness builds a scanner option from config.toml fields.
func OptionFromExecutionStaleness(directory, dateField string, maxAgeDays int, flagValues map[string]string) Option {
	return WithExecutionStaleness(ExecutionStalenessRule{
		Directory:  directory,
		DateField:  dateField,
		MaxAgeDays: maxAgeDays,
		FlagValues: flagValues,
	})
}

// OptionsFromExecutionStaleness returns nil when directory is unset.
func OptionsFromExecutionStaleness(directory, dateField string, maxAgeDays int, flagValues map[string]string) []Option {
	rule := ExecutionStalenessRule{
		Directory:  directory,
		DateField:  dateField,
		MaxAgeDays: maxAgeDays,
		FlagValues: flagValues,
	}
	if !rule.Enabled() {
		return nil
	}
	return []Option{WithExecutionStaleness(rule)}
}

// OptionsFromConfig returns the scanner options for the opt-in rules enabled
// in the [janitor] section of config.toml.
func OptionsFromConfig(jc config.JanitorConfig) []Option {
	es := jc.ExecutionStaleness
	opts := OptionsFromExecutionStaleness(es.Directory, es.DateField, es.MaxAgeDays, es.FlagValues)
	return append(opts, OptionsFromExternalLinks(jc.ExternalLinkCheck, jc.ExternalLinkTimeout, jc.ExternalLinkIgnore, jc.ExternalLinkCacheTTL, jc.ExternalLinkAllowPrivate)...)
}

func New(root string, store storage.Storage, searcher search.Searcher, staleDays int, opts ...Option) *Scanner {
	s := &Scanner{
		root:      root,
		store:     store,
		searcher:  searcher,
		staleDays: staleDays,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

type pageInfo struct {
	path        string
	content     []byte
	frontmatter map[string]any
	bodyText    string
	title       string
	wikiLinks   []string
}

var decisionPatterns = regexp.MustCompile(
	`(?i)(?:we decided|decision:|chose .+ over .+|agreed to|the decision was)`,
)

func (s *Scanner) Scan(ctx context.Context) (*ScanResult, error) {
	pages, err := s.collectPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("janitor: walk: %w", err)
	}

	result := &ScanResult{
		Scanned:   len(pages),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	existingPaths := make(map[string]bool, len(pages))
	for _, p := range pages {
		existingPaths[strings.ToLower(p.path)] = true
		for _, form := range links.TargetForms(p.path) {
			existingPaths[strings.ToLower(form)] = true
		}
	}

	pagesWithIssues := make(map[string]bool)

	for _, p := range pages {
		issues := s.checkPage(ctx, p, existingPaths)
		for _, is := range issues {
			pagesWithIssues[is.Path] = true
		}
		result.Issues = append(result.Issues, issues...)
	}

	result.Issues = append(result.Issues, s.checkOrphans(ctx, pages)...)
	result.Issues = append(result.Issues, s.checkDuplicates(pages)...)
	result.Issues = append(result.Issues, s.checkContradictions(pages)...)
	result.Issues = append(result.Issues, s.checkExecutionStaleness(pages)...)
	result.Issues = append(result.Issues, s.checkExternalLinks(ctx, pages)...)

	for _, is := range result.Issues {
		pagesWithIssues[is.Path] = true
	}
	result.Healthy = result.Scanned - len(pagesWithIssues)
	if result.Healthy < 0 {
		result.Healthy = 0
	}

	return result, nil
}

func (s *Scanner) collectPages(ctx context.Context) ([]pageInfo, error) {
	var pages []pageInfo
	err := storage.Walk(ctx, s.store, "/", func(e storage.Entry) error {
		raw, rerr := s.store.Read(ctx, e.Path)
		if rerr != nil {
			return nil
		}
		fm, _ := markdown.Frontmatter(raw)
		body := markdown.BodyAfterFrontmatter(raw)
		title := extractTitle(fm, raw)

		pages = append(pages, pageInfo{
			path:        e.Path,
			content:     raw,
			frontmatter: fm,
			bodyText:    body,
			title:       title,
			wikiLinks:   links.Extract(raw),
		})
		return nil
	})
	return pages, err
}

func (s *Scanner) checkPage(ctx context.Context, p pageInfo, existing map[string]bool) []Issue {
	var issues []Issue

	// Empty page
	if len(strings.TrimSpace(p.bodyText)) < 50 {
		issues = append(issues, Issue{
			Kind:       IssueEmptyPage,
			Path:       p.path,
			Message:    "page has less than 50 characters of content",
			Severity:   "warning",
			Suggestion: "add meaningful content or remove the page",
		})
	}

	// Missing owner
	if _, ok := p.frontmatter["owner"]; !ok {
		issues = append(issues, Issue{
			Kind:       IssueMissingOwner,
			Path:       p.path,
			Message:    "no owner field in frontmatter",
			Severity:   "info",
			Suggestion: "add `owner: <name>` to the YAML frontmatter",
		})
	}

	// Missing status
	if _, ok := p.frontmatter["status"]; !ok {
		issues = append(issues, Issue{
			Kind:       IssueMissingStatus,
			Path:       p.path,
			Message:    "no status field in frontmatter",
			Severity:   "info",
			Suggestion: "add `status: draft|published|archived` to the YAML frontmatter",
		})
	}

	// Stale detection
	issues = append(issues, s.checkStale(p)...)

	// Memory expiration
	issues = append(issues, s.checkExpiredMemory(ctx, p)...)

	// No review date (has owner but no next-review)
	if _, hasOwner := p.frontmatter["owner"]; hasOwner {
		if _, hasReview := p.frontmatter["next-review"]; !hasReview {
			issues = append(issues, Issue{
				Kind:       IssueNoReviewDate,
				Path:       p.path,
				Message:    "has an owner but no next-review date",
				Severity:   "info",
				Suggestion: "add `next-review: YYYY-MM-DD` to the YAML frontmatter",
			})
		}
	}

	// Broken links
	for _, target := range links.Unique(p.wikiLinks) {
		// A local scan cannot distinguish an inaccessible space from a missing
		// one. Malformed targets are still broken regardless of permissions.
		if s.view.Lookup == nil {
			if ref, ok := links.ParseWikiTarget(target); ok && ref.Space != "" {
				continue
			}
		}
		if !s.view.HasTarget(ctx, target, func(page string) bool { return existing[page] }) {
			issues = append(issues, Issue{
				Kind:     IssueBrokenLink,
				Path:     p.path,
				Message:  fmt.Sprintf("[[%s]] doesn't resolve to any file", target),
				Related:  []string{target},
				Severity: "error",
			})
		}
	}

	for _, src := range markdown.AppSources(string(p.content)) {
		if issue, broken := s.checkAppSrc(ctx, p.path, src); broken {
			issues = append(issues, issue)
		}
	}

	// Decision language in non-decisions path
	if !strings.HasPrefix(p.path, "decisions/") && decisionPatterns.MatchString(p.bodyText) {
		issues = append(issues, Issue{
			Kind:       IssueDecisionFound,
			Path:       p.path,
			Message:    "contains decision language but is not in decisions/",
			Severity:   "info",
			Suggestion: "consider extracting the decision into decisions/ using the decision template",
		})
	}

	return issues
}

func (s *Scanner) checkStale(p pageInfo) []Issue {
	now := time.Now()
	var issues []Issue

	reviewed, ok := fmDateField(p.frontmatter, "reviewed")
	if !ok {
		reviewed, ok = fmDateField(p.frontmatter, "last-reviewed")
	}
	if ok {
		if now.Sub(reviewed).Hours()/24 > float64(s.staleDays) {
			issues = append(issues, Issue{
				Kind:       IssueStale,
				Path:       p.path,
				Message:    fmt.Sprintf("last reviewed %s (%d+ days ago)", reviewed.Format("2006-01-02"), s.staleDays),
				Severity:   "warning",
				Suggestion: "review the page and update the `reviewed` date",
			})
		}
	}

	if nextReview, ok := fmDateField(p.frontmatter, "next-review"); ok {
		if now.After(nextReview) {
			issues = append(issues, Issue{
				Kind:       IssueStale,
				Path:       p.path,
				Message:    fmt.Sprintf("next-review date %s is in the past", nextReview.Format("2006-01-02")),
				Severity:   "warning",
				Suggestion: "review the page and set a new next-review date",
			})
		}
	}

	return issues
}

func (s *Scanner) checkOrphans(ctx context.Context, pages []pageInfo) []Issue {
	linker, ok := s.searcher.(links.Linker)
	if !ok {
		return nil
	}

	var issues []Issue
	for _, p := range pages {
		if p.path == "index.md" || p.path == "SCHEMA.md" || p.path == "log.md" {
			continue
		}
		view := s.view
		view.Linker = linker
		entries, err := view.Backlinks(ctx, p.path)
		if err != nil {
			continue
		}
		if len(entries) == 0 {
			issues = append(issues, Issue{
				Kind:       IssueOrphan,
				Path:       p.path,
				Message:    "no inbound wiki links point to this page",
				Severity:   "info",
				Suggestion: "link to this page from index.md or a related page",
			})
		}
	}
	return issues
}

func (s *Scanner) checkDuplicates(pages []pageInfo) []Issue {
	type titleEntry struct {
		path  string
		title string
	}
	var titled []titleEntry
	for _, p := range pages {
		if p.title != "" {
			titled = append(titled, titleEntry{path: p.path, title: strings.ToLower(p.title)})
		}
	}

	var issues []Issue
	seen := make(map[string]bool)
	for i := 0; i < len(titled); i++ {
		for j := i + 1; j < len(titled); j++ {
			if titled[i].title == titled[j].title {
				key := titled[i].path + "~" + titled[j].path
				if seen[key] {
					continue
				}
				seen[key] = true
				issues = append(issues, Issue{
					Kind:       IssueDuplicate,
					Path:       titled[i].path,
					Message:    fmt.Sprintf("identical title %q also found in %s", titled[i].title, titled[j].path),
					Related:    []string{titled[j].path},
					Severity:   "warning",
					Suggestion: "merge or disambiguate these pages",
				})
			}
		}
	}
	return issues
}

func (s *Scanner) checkContradictions(pages []pageInfo) []Issue {
	type sotPage struct {
		path string
		tags []string
	}
	var sotPages []sotPage
	for _, p := range pages {
		if sot, ok := p.frontmatter["source-of-truth"]; ok {
			if b, ok := sot.(bool); ok && b {
				tags := extractTags(p.frontmatter)
				sotPages = append(sotPages, sotPage{path: p.path, tags: tags})
			}
		}
	}

	var issues []Issue
	for i := 0; i < len(sotPages); i++ {
		for j := i + 1; j < len(sotPages); j++ {
			if overlaps := tagOverlap(sotPages[i].tags, sotPages[j].tags); len(overlaps) > 0 {
				issues = append(issues, Issue{
					Kind:       IssueContradiction,
					Path:       sotPages[i].path,
					Message:    fmt.Sprintf("both claim source-of-truth with overlapping tags %v; also: %s", overlaps, sotPages[j].path),
					Related:    []string{sotPages[j].path},
					Severity:   "error",
					Suggestion: "resolve which page is the authoritative source for these topics",
				})
			}
		}
	}
	return issues
}

func extractTitle(fm map[string]any, content []byte) string {
	if t, ok := fm["title"]; ok {
		if s, ok := t.(string); ok && s != "" {
			return s
		}
	}
	parsed, err := markdown.Parse(content)
	if err != nil {
		return ""
	}
	for _, h := range parsed.Headings {
		if h.Level == 1 {
			return h.Text
		}
	}
	return ""
}

func extractTags(fm map[string]any) []string {
	val, ok := fm["tags"]
	if !ok {
		return nil
	}
	switch v := val.(type) {
	case []any:
		tags := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				tags = append(tags, strings.ToLower(s))
			}
		}
		return tags
	case string:
		if v != "" {
			return []string{strings.ToLower(v)}
		}
	}
	return nil
}

func tagOverlap(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return nil
	}
	set := make(map[string]bool, len(a))
	for _, t := range a {
		set[t] = true
	}
	var overlap []string
	for _, t := range b {
		if set[t] {
			overlap = append(overlap, t)
		}
	}
	return overlap
}

func (s *Scanner) checkExecutionStaleness(pages []pageInfo) []Issue {
	if s.executionStaleness == nil {
		return nil
	}
	rule := s.executionStaleness
	dir := strings.TrimPrefix(strings.TrimSpace(rule.Directory), "/")
	if dir == "" {
		return nil
	}
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}

	dateField := strings.TrimSpace(rule.DateField)
	if dateField == "" {
		dateField = "last_executed"
	}
	maxAge := rule.MaxAgeDays
	if maxAge <= 0 {
		maxAge = s.staleDays
		if maxAge <= 0 {
			maxAge = DefaultStaleDays
		}
	}

	now := time.Now()
	var issues []Issue
	for _, p := range pages {
		if !strings.HasPrefix(p.path, dir) {
			continue
		}

		for field, want := range rule.FlagValues {
			if fmStringField(p.frontmatter, field) == want {
				issues = append(issues, Issue{
					Kind:       IssueExecutionStale,
					Path:       p.path,
					Message:    fmt.Sprintf("%s is %q", field, want),
					Severity:   "warning",
					Suggestion: "review the runbook and update execution metadata after remediation",
				})
			}
		}

		if executed, ok := fmDateField(p.frontmatter, dateField); ok {
			if now.Sub(executed).Hours()/24 > float64(maxAge) {
				issues = append(issues, Issue{
					Kind:       IssueExecutionStale,
					Path:       p.path,
					Message:    fmt.Sprintf("%s %s is older than %d days", dateField, executed.Format("2006-01-02"), maxAge),
					Severity:   "warning",
					Suggestion: fmt.Sprintf("execute the runbook and update %s", dateField),
				})
			}
		}
	}
	return issues
}

func (s *Scanner) checkExpiredMemory(ctx context.Context, p pageInfo) []Issue {
	now := time.Now().UTC()

	if raw, hasKey := p.frontmatter["expires_at"]; hasKey {
		expiresAt, ok := fmDateField(p.frontmatter, "expires_at")
		if !ok {
			return []Issue{{
				Kind:       IssueExpiredMemory,
				Path:       p.path,
				Message:    fmt.Sprintf("expires_at value %q is not a valid date (expected RFC3339 or YYYY-MM-DD)", fmt.Sprint(raw)),
				Severity:   "warning",
				Suggestion: "use a valid date format, e.g. expires_at: 2026-12-31 or expires_at: 2026-12-31T00:00:00Z",
			}}
		}
		if now.After(expiresAt) {
			return []Issue{{
				Kind:       IssueExpiredMemory,
				Path:       p.path,
				Message:    fmt.Sprintf("memory expired at %s", expiresAt.Format(time.RFC3339)),
				Severity:   "info",
				Suggestion: "update or remove expires_at, or archive the page",
			}}
		}
		return nil
	}

	ttlRaw, ok := p.frontmatter["ttl"].(string)
	if !ok || strings.TrimSpace(ttlRaw) == "" {
		return nil
	}
	ttl, ok := parseTTL(strings.TrimSpace(ttlRaw))
	if !ok {
		return []Issue{{
			Kind:       IssueExpiredMemory,
			Path:       p.path,
			Message:    fmt.Sprintf("ttl value %q is not a supported format (use e.g. 7d, 24h)", ttlRaw),
			Severity:   "warning",
			Suggestion: "use a supported TTL format: <number>d for days or <number>h for hours",
		}}
	}

	base, ok := fmDateField(p.frontmatter, "created")
	if !ok {
		if ent, err := s.store.Stat(ctx, p.path); err == nil && ent != nil && !ent.ModTime.IsZero() {
			base = ent.ModTime.UTC()
			ok = true
		}
	}
	if !ok {
		return nil
	}
	if now.After(base.Add(ttl)) {
		return []Issue{{
			Kind:       IssueExpiredMemory,
			Path:       p.path,
			Message:    fmt.Sprintf("memory TTL %s elapsed (base %s)", ttlRaw, base.Format(time.RFC3339)),
			Severity:   "info",
			Suggestion: "refresh the page or remove the ttl field",
		}}
	}
	return nil
}

const (
	maxTTLDays  = 106751 // prevent int64 nanosecond overflow (~292 years)
	maxTTLHours = 2562047
)

func parseTTL(raw string) (time.Duration, bool) {
	var n int
	var unit string
	if _, err := fmt.Sscanf(raw, "%d%s", &n, &unit); err != nil || n <= 0 {
		return 0, false
	}
	switch unit {
	case "d":
		if n > maxTTLDays {
			n = maxTTLDays
		}
		return time.Duration(n) * 24 * time.Hour, true
	case "h":
		if n > maxTTLHours {
			n = maxTTLHours
		}
		return time.Duration(n) * time.Hour, true
	default:
		return 0, false
	}
}

func fmStringField(fm map[string]any, key string) string {
	val, ok := fm[key]
	if !ok {
		return ""
	}
	switch v := val.(type) {
	case string:
		return v
	default:
		return fmt.Sprint(v)
	}
}

func fmDateField(fm map[string]any, key string) (time.Time, bool) {
	val, ok := fm[key]
	if !ok {
		return time.Time{}, false
	}
	switch v := val.(type) {
	case string:
		for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05Z"} {
			if t, err := time.Parse(layout, v); err == nil {
				return t, true
			}
		}
	case time.Time:
		return v, true
	}
	return time.Time{}, false
}

func (s *Scanner) checkAppSrc(ctx context.Context, pagePath, src string) (Issue, bool) {
	issue := Issue{
		Kind:       IssueBrokenAppSrc,
		Path:       pagePath,
		Severity:   "error",
		Suggestion: "fix the path (it is relative to the page's folder) or restore the file",
	}
	target, ok := markdown.ResolveAppSrc(pagePath, src)
	switch {
	case !ok:
		issue.Message = fmt.Sprintf("kiwi-app src=%s climbs above the workspace root", src)
		issue.Suggestion = "point it at a file inside the workspace; a leading / starts at the root"
	case target == "":
		issue.Message = fmt.Sprintf("kiwi-app src=%s names the workspace root, not a file", src)
	case !s.store.Exists(ctx, target):
		issue.Message = fmt.Sprintf("kiwi-app src=%s doesn't resolve to any file", src)
		issue.Related = []string{target}
	default:
		return Issue{}, false
	}
	return issue, true
}
