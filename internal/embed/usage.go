package embed

import (
	"context"
	"sync/atomic"
)

// Usage collects the input tokens that providers report for the embedding
// calls made with a context from WithUsage. Not every provider reports usage,
// so InputTokens also says whether anything was reported: a provider that
// stays silent must not read as a call that cost nothing.
type Usage struct {
	tokens   atomic.Int64
	reported atomic.Bool
}

// InputTokens returns the tokens reported so far and whether any provider
// reported at all.
func (u *Usage) InputTokens() (int64, bool) {
	return u.tokens.Load(), u.reported.Load()
}

type usageKey struct{}

// WithUsage returns a context whose embedding calls report their token usage
// into u. It travels with the context so the Embedder interface stays the same
// for every provider.
func WithUsage(ctx context.Context, u *Usage) context.Context {
	return context.WithValue(ctx, usageKey{}, u)
}

// ReportUsage records the input tokens a provider billed for one call. Without
// a Usage in the context it does nothing, so embedders can call it
// unconditionally.
func ReportUsage(ctx context.Context, inputTokens int64) {
	u, _ := ctx.Value(usageKey{}).(*Usage)
	if u == nil || inputTokens < 0 {
		return
	}
	u.tokens.Add(inputTokens)
	u.reported.Store(true)
}
