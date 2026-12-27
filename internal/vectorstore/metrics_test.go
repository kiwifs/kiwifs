package vectorstore

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kiwifs/kiwifs/internal/embed"
)

// usageEmbedder reports tokensPerText for every input, the way an
// OpenAI-compatible provider returns usage with each response.
type usageEmbedder struct {
	tokensPerText int64
	fail          bool
}

func (e *usageEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if e.fail {
		return nil, errors.New("provider unavailable")
	}
	embed.ReportUsage(ctx, e.tokensPerText*int64(len(texts)))
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1}
	}
	return out, nil
}

func (e *usageEmbedder) Dimensions() int { return 1 }

// snapshotEmbed copies the counters, so tests compare deltas and stay
// independent of whatever other tests in the package embedded.
func snapshotEmbed(purpose string) embedCounters {
	embedMetrics.Lock()
	defer embedMetrics.Unlock()
	c := *embedMetrics.by[purpose]
	c.buckets = append([]int64(nil), c.buckets...)
	return c
}

func newMetricsService(t *testing.T, e embed.Embedder) *Service {
	t.Helper()
	svc, err := NewService(t.TempDir(), nil, e, &fakeStore{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { svc.Close() })
	return svc
}

func TestEmbedMetricsCountIndexAndSearch(t *testing.T) {
	svc := newMetricsService(t, &usageEmbedder{tokensPerText: 5})
	ctx := context.Background()
	docBefore, queryBefore := snapshotEmbed(purposeDocument), snapshotEmbed(purposeQuery)

	if err := svc.Index(ctx, "notes/metrics.md", []byte("# Metrics\n\nKiwiFS counts its embedding calls.\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Search(ctx, "embedding calls", 3); err != nil {
		t.Fatal(err)
	}

	doc, query := snapshotEmbed(purposeDocument), snapshotEmbed(purposeQuery)
	chunks := doc.inputs - docBefore.inputs
	if got := doc.requests - docBefore.requests; got != 1 {
		t.Errorf("document requests = %d, want 1", got)
	}
	if chunks < 1 {
		t.Fatalf("document inputs = %d, want at least one chunk", chunks)
	}
	if got := doc.inputTokens - docBefore.inputTokens; got != 5*chunks {
		t.Errorf("document tokens = %d, want %d", got, 5*chunks)
	}
	if got := doc.usageReported - docBefore.usageReported; got != 1 {
		t.Errorf("document usageReported = %d, want 1", got)
	}
	if doc.inputBytes-docBefore.inputBytes <= 0 {
		t.Error("document bytes did not grow")
	}
	if got := query.requests - queryBefore.requests; got != 1 {
		t.Errorf("query requests = %d, want 1", got)
	}
	if got := query.inputTokens - queryBefore.inputTokens; got != 5 {
		t.Errorf("query tokens = %d, want 5", got)
	}
	if got := query.usageReported - queryBefore.usageReported; got != 1 {
		t.Errorf("query usageReported = %d, want 1", got)
	}
	if got := query.inputBytes - queryBefore.inputBytes; got != int64(len("embedding calls")) {
		t.Errorf("query bytes = %d, want %d", got, len("embedding calls"))
	}
	if doc.errors != docBefore.errors || query.errors != queryBefore.errors {
		t.Error("successful calls were counted as errors")
	}
}

func TestEmbedMetricsCountErrors(t *testing.T) {
	svc := newMetricsService(t, &usageEmbedder{fail: true})
	before := snapshotEmbed(purposeQuery)

	if _, err := svc.Search(context.Background(), "anything", 3); err == nil {
		t.Fatal("want the embedder's error")
	}

	after := snapshotEmbed(purposeQuery)
	if after.requests-before.requests != 1 || after.errors-before.errors != 1 {
		t.Errorf("requests +%d, errors +%d; want +1, +1", after.requests-before.requests, after.errors-before.errors)
	}
	if after.inputTokens != before.inputTokens {
		t.Error("a failed call added tokens")
	}
	if after.usageReported != before.usageReported {
		t.Error("a failed call incremented usageReported")
	}
}

func TestEmbedMetricsDistinguishUnreportedFromZeroTokens(t *testing.T) {
	before := snapshotEmbed(purposeQuery)

	// Silent provider: ReportUsage is never called.
	recordEmbed(purposeQuery, []string{"silent"}, &embed.Usage{}, 10*time.Millisecond, nil)
	afterSilent := snapshotEmbed(purposeQuery)
	if afterSilent.requests-before.requests != 1 {
		t.Fatalf("silent requests delta = %d, want 1", afterSilent.requests-before.requests)
	}
	if afterSilent.usageReported != before.usageReported {
		t.Errorf("silent call incremented usageReported: %d -> %d", before.usageReported, afterSilent.usageReported)
	}
	if afterSilent.inputTokens != before.inputTokens {
		t.Errorf("silent call changed inputTokens: %d -> %d", before.inputTokens, afterSilent.inputTokens)
	}

	// Provider that explicitly reports 0 tokens.
	var zeroUsage embed.Usage
	embed.ReportUsage(embed.WithUsage(context.Background(), &zeroUsage), 0)
	recordEmbed(purposeQuery, []string{"zero"}, &zeroUsage, 10*time.Millisecond, nil)
	afterZero := snapshotEmbed(purposeQuery)
	if afterZero.requests-afterSilent.requests != 1 {
		t.Fatalf("zero-token requests delta = %d, want 1", afterZero.requests-afterSilent.requests)
	}
	if afterZero.usageReported-afterSilent.usageReported != 1 {
		t.Errorf("zero-token usageReported delta = %d, want 1", afterZero.usageReported-afterSilent.usageReported)
	}
	if afterZero.inputTokens != afterSilent.inputTokens {
		t.Errorf("zero-token call changed inputTokens: %d -> %d", afterSilent.inputTokens, afterZero.inputTokens)
	}
}

func TestWriteEmbedMetricsFormat(t *testing.T) {
	activateEmbedMetrics()
	recordEmbed(purposeQuery, []string{"hello"}, &embed.Usage{}, 200*time.Millisecond, nil)

	var b strings.Builder
	WriteEmbedMetrics(&b)
	values := map[string]int64{}
	for _, line := range strings.Split(b.String(), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.LastIndex(line, " ")
		if v, err := strconv.ParseInt(line[i+1:], 10, 64); err == nil {
			values[line[:i]] = v
		}
	}
	out := b.String()
	for _, want := range []string{
		"# TYPE kiwi_embed_requests_total counter",
		"# TYPE kiwi_embed_request_errors_total counter",
		"# TYPE kiwi_embed_inputs_total counter",
		"# TYPE kiwi_embed_input_bytes_total counter",
		"# TYPE kiwi_embed_input_tokens_total counter",
		"# TYPE kiwi_embed_usage_reported_total counter",
		"# TYPE kiwi_embed_duration_seconds histogram",
		`kiwi_embed_requests_total{purpose="document"}`,
		`kiwi_embed_usage_reported_total{purpose="query"}`,
		`kiwi_embed_duration_seconds_sum{purpose="query"}`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("metrics output lacks %q", want)
		}
	}
	inf := values[`kiwi_embed_duration_seconds_bucket{purpose="query",le="+Inf"}`]
	if count := values[`kiwi_embed_duration_seconds_count{purpose="query"}`]; inf != count || count < 1 {
		t.Errorf("+Inf bucket %d, count %d: want equal and at least 1", inf, count)
	}
	fast := values[`kiwi_embed_duration_seconds_bucket{purpose="query",le="0.1"}`]
	slower := values[`kiwi_embed_duration_seconds_bucket{purpose="query",le="0.25"}`]
	if slower-fast < 1 {
		t.Errorf("le=0.25 bucket %d should hold the 200ms call that le=0.1 (%d) does not", slower, fast)
	}
}

func TestWriteEmbedMetricsSilentWithoutService(t *testing.T) {
	embedMetrics.Lock()
	was := embedMetrics.active
	embedMetrics.active = false
	embedMetrics.Unlock()
	t.Cleanup(func() {
		embedMetrics.Lock()
		embedMetrics.active = was
		embedMetrics.Unlock()
	})

	var b strings.Builder
	WriteEmbedMetrics(&b)
	if b.Len() != 0 {
		t.Fatalf("wrote metrics without a vector service:\n%s", b.String())
	}
}
