package vectorstore

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"sync"
	"time"

	"github.com/kiwifs/kiwifs/internal/embed"
)

const (
	purposeDocument = "document"
	purposeQuery    = "query"
)

var embedPurposes = []string{purposeDocument, purposeQuery}

// The default OpenAI timeout is 30s, so the last bucket still separates slow
// calls from ones that ran into it.
var embedDurationBuckets = []float64{0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

type embedCounters struct {
	requests      int64
	errors        int64
	inputs        int64
	inputBytes    int64
	inputTokens   int64
	usageReported int64
	seconds       float64
	buckets       []int64
}

// The counters are process-wide: every space runs its own Service, and
// /metrics reports the server as a whole.
var embedMetrics = struct {
	sync.Mutex
	active bool
	by     map[string]*embedCounters
}{by: map[string]*embedCounters{
	purposeDocument: {buckets: make([]int64, len(embedDurationBuckets))},
	purposeQuery:    {buckets: make([]int64, len(embedDurationBuckets))},
}}

func activateEmbedMetrics() {
	embedMetrics.Lock()
	embedMetrics.active = true
	embedMetrics.Unlock()
}

func meterEmbed(ctx context.Context, purpose string, texts []string) (context.Context, func(error)) {
	usage := &embed.Usage{}
	start := time.Now()
	return embed.WithUsage(ctx, usage), func(err error) {
		recordEmbed(purpose, texts, usage, time.Since(start), err)
	}
}

func recordEmbed(purpose string, texts []string, usage *embed.Usage, took time.Duration, err error) {
	var size int64
	for _, t := range texts {
		size += int64(len(t))
	}
	tokens, reported := usage.InputTokens()
	secs := took.Seconds()

	embedMetrics.Lock()
	defer embedMetrics.Unlock()
	c := embedMetrics.by[purpose]
	c.requests++
	if err != nil {
		c.errors++
	}
	c.inputs += int64(len(texts))
	c.inputBytes += size
	if reported {
		c.usageReported++
		c.inputTokens += tokens
	}
	c.seconds += secs
	for i, le := range embedDurationBuckets {
		if secs <= le {
			c.buckets[i]++
		}
	}
}

// WriteEmbedMetrics writes the embedding counters in the Prometheus text
// format. It writes nothing until a Service exists, so a server without
// vector search exports no empty series.
func WriteEmbedMetrics(w io.Writer) {
	embedMetrics.Lock()
	defer embedMetrics.Unlock()
	if !embedMetrics.active {
		return
	}
	counter := func(name, help string, value func(*embedCounters) int64) {
		fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n", name, help, name)
		for _, p := range embedPurposes {
			fmt.Fprintf(w, "%s{purpose=%q} %d\n", name, p, value(embedMetrics.by[p]))
		}
	}
	counter("kiwi_embed_requests_total",
		"Embedding calls, by purpose: indexing a page (document) or a search (query).",
		func(c *embedCounters) int64 { return c.requests })
	counter("kiwi_embed_request_errors_total",
		"Embedding calls that failed.",
		func(c *embedCounters) int64 { return c.errors })
	counter("kiwi_embed_inputs_total",
		"Texts sent for embedding: page chunks or search queries.",
		func(c *embedCounters) int64 { return c.inputs })
	counter("kiwi_embed_input_bytes_total",
		"Bytes of text sent for embedding.",
		func(c *embedCounters) int64 { return c.inputBytes })
	counter("kiwi_embed_input_tokens_total",
		"Input tokens the embedding provider reported. Compare with kiwi_embed_usage_reported_total to distinguish unreported usage from zero tokens.",
		func(c *embedCounters) int64 { return c.inputTokens })
	counter("kiwi_embed_usage_reported_total",
		"Embedding calls for which the provider reported token usage.",
		func(c *embedCounters) int64 { return c.usageReported })

	const hist = "kiwi_embed_duration_seconds"
	fmt.Fprintf(w, "# HELP %s Time spent in embedding calls.\n# TYPE %s histogram\n", hist, hist)
	for _, p := range embedPurposes {
		c := embedMetrics.by[p]
		for i, le := range embedDurationBuckets {
			fmt.Fprintf(w, "%s_bucket{purpose=%q,le=%q} %d\n", hist, p, strconv.FormatFloat(le, 'g', -1, 64), c.buckets[i])
		}
		fmt.Fprintf(w, "%s_bucket{purpose=%q,le=\"+Inf\"} %d\n", hist, p, c.requests)
		fmt.Fprintf(w, "%s_sum{purpose=%q} %s\n", hist, p, strconv.FormatFloat(c.seconds, 'g', -1, 64))
		fmt.Fprintf(w, "%s_count{purpose=%q} %d\n", hist, p, c.requests)
	}
}
