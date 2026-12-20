// Package embed defines the Embedder interface and ships three built-in
// implementations: OpenAI, Ollama, and a generic HTTP escape hatch. Any
// implementation can be paired with any vector store via config.
package embed

import (
	"context"
	"fmt"
)

// Embedder converts text into fixed-width float32 vectors. Implementations
// are expected to batch their input for throughput; callers should always
// pass the full batch they have.
type Embedder interface {
	// Embed produces one vector per input string, in the same order.
	Embed(ctx context.Context, texts []string) ([][]float32, error)
	// Dimensions reports the vector width. The vector store needs this at
	// init to size its storage. Zero is allowed only when the embedder
	// learns it lazily from the first call.
	Dimensions() int
}

// truncate is shared by the HTTP-backed embedders to bound error-response
// bodies in log/error output.
func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// embedInBatches splits texts into requests of at most max inputs and joins
// the results in order. A document with more chunks than a provider accepts
// per request would otherwise fail the whole ingest with a 400. Token usage
// is reported per request, so the totals add up across batches.
func embedInBatches(ctx context.Context, texts []string, max int, embedBatch func(context.Context, []string) ([][]float32, error)) ([][]float32, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	if len(texts) <= max {
		return embedBatch(ctx, texts)
	}
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += max {
		end := min(start+max, len(texts))
		vecs, err := embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, err
		}
		if len(vecs) != end-start {
			return nil, fmt.Errorf("embedder returned %d vectors for %d inputs", len(vecs), end-start)
		}
		out = append(out, vecs...)
	}
	return out, nil
}
