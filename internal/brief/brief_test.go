package brief

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/search"
	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/kiwifs/kiwifs/internal/tokenize"
)

type stubSearcher struct {
	results []search.Result
	err     error
}

func (s *stubSearcher) Search(_ context.Context, _ string, limit, _ int, prefix string) ([]search.Result, error) {
	if s.err != nil {
		return nil, s.err
	}
	var out []search.Result
	for _, r := range s.results {
		if prefix != "" && !strings.HasPrefix(r.Path, prefix) {
			continue
		}
		out = append(out, r)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *stubSearcher) Index(context.Context, string, []byte) error { return nil }
func (s *stubSearcher) Remove(context.Context, string) error        { return nil }
func (s *stubSearcher) Reindex(context.Context) (int, error)        { return 0, nil }
func (s *stubSearcher) Close() error                                { return nil }

type stubStore struct {
	files map[string][]byte
	errs  map[string]error
}

func (s *stubStore) Read(_ context.Context, path string) ([]byte, error) {
	if err, ok := s.errs[path]; ok {
		return nil, err
	}
	b, ok := s.files[path]
	if !ok {
		return nil, fmt.Errorf("missing %s", path)
	}
	return b, nil
}

func (s *stubStore) Write(context.Context, string, []byte) error           { return nil }
func (s *stubStore) Delete(context.Context, string) error                  { return nil }
func (s *stubStore) List(context.Context, string) ([]storage.Entry, error) { return nil, nil }
func (s *stubStore) Stat(context.Context, string) (*storage.Entry, error)  { return nil, nil }
func (s *stubStore) Exists(_ context.Context, path string) bool            { _, ok := s.files[path]; return ok }
func (s *stubStore) AbsPath(path string) string                            { return path }

func TestAssembleValidationAndErrors(t *testing.T) {
	s := &stubSearcher{}
	st := &stubStore{}

	if _, err := Assemble(context.Background(), s, nil, st, Request{Query: "   \t\n"}); err == nil {
		t.Fatal("expected error for blank query")
	}

	if _, err := Assemble(context.Background(), s, nil, st, Request{
		Query:    "deployment",
		Encoding: "no-such-encoding",
	}); err == nil || !strings.Contains(err.Error(), "tokenizer") {
		t.Fatalf("err = %v, want tokenizer error", err)
	}

	wantErr := errors.New("search backend down")
	if _, err := Assemble(context.Background(), &stubSearcher{err: wantErr}, nil, st, Request{Query: "deploy"}); err == nil || !strings.Contains(err.Error(), wantErr.Error()) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Assemble(ctx, &stubSearcher{results: []search.Result{{Path: "a.md"}}}, nil, &stubStore{
		files: map[string][]byte{"a.md": []byte("# A\n\nhello")},
	}, Request{Query: "hello"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestAssembleSkipsUnreadableAndEmptyPages(t *testing.T) {
	s := &stubSearcher{results: []search.Result{
		{Path: "missing.md"},
		{Path: "frontmatter-only.md"},
		{Path: "good.md"},
	}}
	st := &stubStore{
		files: map[string][]byte{
			"frontmatter-only.md": []byte("---\ntitle: Empty\n---\n   \n"),
			"good.md":             []byte("---\ntitle: Kept Page\n---\n\nbody text\n"),
		},
		errs: map[string]error{
			"missing.md": errors.New("permission denied"),
		},
	}

	pack, err := Assemble(context.Background(), s, nil, st, Request{Query: "body"})
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Items) != 1 || pack.Items[0].Path != "good.md" || pack.Items[0].Title != "Kept Page" {
		t.Fatalf("items = %+v", pack.Items)
	}
	if len(pack.Dropped) != 2 {
		t.Fatalf("dropped = %+v, want 2 entries", pack.Dropped)
	}
	if pack.Dropped[0].Path != "missing.md" || pack.Dropped[0].Reason != ReasonUnreadable {
		t.Errorf("dropped[0] = %+v", pack.Dropped[0])
	}
	if pack.Dropped[1].Path != "frontmatter-only.md" || pack.Dropped[1].Reason != ReasonEmpty {
		t.Errorf("dropped[1] = %+v", pack.Dropped[1])
	}
}

func TestAssembleOversizedPageDoesNotBlockSmallerFollower(t *testing.T) {
	giant := strings.Repeat("alpha beta gamma ", 150)
	s := &stubSearcher{results: []search.Result{
		{Path: "giant.md"},
		{Path: "tiny.md"},
	}}
	st := &stubStore{files: map[string][]byte{
		"giant.md": []byte(giant),
		"tiny.md":  []byte("# Tiny\n\nsmall note"),
	}}

	pack, err := Assemble(context.Background(), s, nil, st, Request{
		Query:        "alpha",
		BudgetTokens: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Items) != 1 || pack.Items[0].Path != "tiny.md" {
		t.Fatalf("items = %+v, want tiny.md", pack.Items)
	}
	if len(pack.Dropped) != 1 || pack.Dropped[0].Path != "giant.md" || pack.Dropped[0].Reason != ReasonBudgetExhausted || pack.Dropped[0].Tokens <= 20 {
		t.Fatalf("dropped = %+v", pack.Dropped)
	}
}

func TestAssembleFitsSectionsInDocumentOrder(t *testing.T) {
	counter, err := tokenize.NewCounter("")
	if err != nil {
		t.Fatal(err)
	}
	sec1 := "## Intro\n\nkubernetes rollout plan."
	sec2 := "## Padding\n\n" + strings.Repeat("unrelated filler words. ", 60)
	sec3 := "## Alerts\n\nkubernetes latency alerts and runbook."
	body := strings.Join([]string{sec1, sec2, sec3}, "\n\n")

	budget := counter.Count(sec1) + counter.Count(sec3) + 5
	if budget >= counter.Count(body) {
		t.Fatalf("test setup bug: budget %d >= whole %d", budget, counter.Count(body))
	}

	s := &stubSearcher{results: []search.Result{{Path: "runbook.md"}}}
	st := &stubStore{files: map[string][]byte{"runbook.md": []byte(body)}}

	pack, err := Assemble(context.Background(), s, nil, st, Request{
		Query:        "kubernetes alerts",
		BudgetTokens: budget,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Items) != 2 {
		t.Fatalf("items = %+v, want 2 sections", pack.Items)
	}
	if pack.Items[0].Heading != "Intro" || pack.Items[1].Heading != "Alerts" {
		t.Errorf("headings order = [%q, %q], want [Intro, Alerts]", pack.Items[0].Heading, pack.Items[1].Heading)
	}
	for _, it := range pack.Items {
		if !it.Partial {
			t.Errorf("expected Partial=true for %+v", it)
		}
	}
	if pack.UsedTokens != pack.Items[0].Tokens+pack.Items[1].Tokens {
		t.Errorf("UsedTokens = %d, sum = %d", pack.UsedTokens, pack.Items[0].Tokens+pack.Items[1].Tokens)
	}
	if len(pack.Dropped) != 1 || pack.Dropped[0].Heading != "Padding" || pack.Dropped[0].Reason != ReasonSectionsDropped {
		t.Fatalf("dropped = %+v", pack.Dropped)
	}
}

func TestAssembleDefaultsAndBounds(t *testing.T) {
	results := make([]search.Result, 130)
	files := make(map[string][]byte, 130)
	for i := range results {
		p := fmt.Sprintf("p%03d.md", i)
		results[i] = search.Result{Path: p}
		files[p] = []byte("# Note\n\ncontent")
	}
	s := &stubSearcher{results: results}
	st := &stubStore{files: files}

	defPack, err := Assemble(context.Background(), s, nil, st, Request{Query: "content"})
	if err != nil {
		t.Fatal(err)
	}
	if defPack.BudgetTokens != DefaultBudgetTokens {
		t.Errorf("BudgetTokens = %d, want %d", defPack.BudgetTokens, DefaultBudgetTokens)
	}
	if defPack.Candidates != DefaultMaxPages {
		t.Errorf("Candidates = %d, want %d", defPack.Candidates, DefaultMaxPages)
	}

	cappedPack, err := Assemble(context.Background(), s, nil, st, Request{
		Query:        "content",
		BudgetTokens: -5,
		MaxPages:     500,
	})
	if err != nil {
		t.Fatal(err)
	}
	if cappedPack.BudgetTokens != 0 || len(cappedPack.Items) != 0 {
		t.Errorf("negative budget should yield 0 budget and 0 items, got budget=%d items=%d", cappedPack.BudgetTokens, len(cappedPack.Items))
	}
	if cappedPack.Candidates != maxCandidatePages || len(cappedPack.Dropped) != maxCandidatePages {
		t.Errorf("Candidates=%d Dropped=%d, want %d", cappedPack.Candidates, len(cappedPack.Dropped), maxCandidatePages)
	}
}

func TestPageTitlePrecedence(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		path string
		want string
	}{
		{
			name: "frontmatter title wins over h1",
			raw:  "---\ntitle: \"  Meta Title  \"\n---\n# Heading Title\n\nbody\n",
			path: "dir/file.md",
			want: "Meta Title",
		},
		{
			name: "h1 wins over filename",
			raw:  "## Sub\n\n# Primary Heading\n\nbody\n",
			path: "dir/fallback-name.md",
			want: "Primary Heading",
		},
		{
			name: "basename without extension fallback",
			raw:  "plain text without headings\n",
			path: "spaces/notes/incident-2026.md",
			want: "incident-2026",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := pageTitle([]byte(tc.raw), tc.path); got != tc.want {
				t.Errorf("pageTitle() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestQueryTermsAndTermOverlap(t *testing.T) {
	terms := queryTerms(`"Kubernetes", to Go in API; API!`)
	want := []string{"kubernetes", "api"}
	if !reflect.DeepEqual(terms, want) {
		t.Fatalf("queryTerms = %v, want %v", terms, want)
	}
	if got := termOverlap("anything", nil); got != 0 {
		t.Errorf("termOverlap with empty terms = %d, want 0", got)
	}
	if got := termOverlap("KUBERNETES cluster API gateway api", terms); got != 2 {
		t.Errorf("termOverlap = %d, want 2 distinct hits", got)
	}
}
