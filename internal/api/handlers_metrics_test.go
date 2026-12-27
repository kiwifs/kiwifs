package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kiwifs/kiwifs/internal/vectorstore"
)

type metricsTestEmbedder struct{}

func (metricsTestEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range out {
		out[i] = []float32{1}
	}
	return out, nil
}

func (metricsTestEmbedder) Dimensions() int { return 1 }

type metricsTestStore struct{}

func (metricsTestStore) Upsert(context.Context, []vectorstore.Chunk) error { return nil }
func (metricsTestStore) RemoveByPath(context.Context, string) error        { return nil }
func (metricsTestStore) Search(context.Context, []float32, int) ([]vectorstore.Result, error) {
	return nil, nil
}
func (metricsTestStore) GetVectors(context.Context, string) ([]vectorstore.Chunk, error) {
	return nil, nil
}
func (metricsTestStore) Reset(context.Context) error        { return nil }
func (metricsTestStore) Count(context.Context) (int, error) { return 0, nil }
func (metricsTestStore) Close() error                       { return nil }

func TestMetricsIncludesEmbeddingCounters(t *testing.T) {
	svc, err := vectorstore.NewService(t.TempDir(), nil, metricsTestEmbedder{}, metricsTestStore{}, vectorstore.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	if _, err := svc.Search(context.Background(), "wiring", 1); err != nil {
		t.Fatal(err)
	}

	s := buildTestServer(t)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/metrics status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"kiwi_build_info", `kiwi_embed_requests_total{purpose="query"}`, `kiwi_embed_usage_reported_total{purpose="query"}`, "kiwi_embed_duration_seconds_count"} {
		if !strings.Contains(body, want) {
			t.Errorf("/metrics lacks %q", want)
		}
	}
}
