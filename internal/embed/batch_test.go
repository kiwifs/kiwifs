package embed

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A markdown page that chunks into more pieces than one provider request
// accepts (Cohere: 96, Voyage: 128, OpenAI: 2048) used to go out as a single
// oversized request that the API rejected, failing the whole file's ingest.
func TestEmbedSplitsLargeDocumentIntoProviderSizedRequests(t *testing.T) {
	cases := []struct {
		name  string
		path  string
		field string
		reply func(n int) string
		build func(url string) (Embedder, error)
		max   int
	}{
		{"openai", "/v1/embeddings", "input", dataReply, func(u string) (Embedder, error) { return NewOpenAI("k", "m", u, 1) }, openAIMaxBatch},
		{"voyage", "/v1/embeddings", "input", voyageReply, func(u string) (Embedder, error) { return NewVoyage("k", "m", u, 1) }, voyageMaxBatch},
		{"cohere", "/v2/embed", "texts", cohereReply, func(u string) (Embedder, error) { return NewCohere("k", "m", u, 1) }, cohereMaxBatch},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var sizes []int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				var in []string
				if err := json.Unmarshal(req[tc.field], &in); err != nil {
					t.Error(err)
				}
				sizes = append(sizes, len(in))
				if len(in) > tc.max {
					http.Error(w, "too many inputs", http.StatusBadRequest)
					return
				}
				fmt.Fprint(w, tc.reply(len(in)))
			}))
			defer srv.Close()

			e, err := tc.build(srv.URL)
			if err != nil {
				t.Fatal(err)
			}
			texts := make([]string, 2*tc.max+5)
			for i := range texts {
				texts[i] = fmt.Sprintf("chunk %d", i)
			}
			var u Usage
			vecs, err := e.Embed(WithUsage(context.Background(), &u), texts)
			if err != nil {
				t.Fatalf("Embed: %v (request sizes %v)", err, sizes)
			}
			if len(vecs) != len(texts) {
				t.Fatalf("got %d vectors for %d inputs", len(vecs), len(texts))
			}
			if len(sizes) != 3 {
				t.Fatalf("want 3 requests, got sizes %v", sizes)
			}
		})
	}
}

func TestEmbedEmptyInputSendsNoRequest(t *testing.T) {
	called := false
	_, err := embedInBatches(context.Background(), nil, 2, func(context.Context, []string) ([][]float32, error) {
		called = true
		return nil, nil
	})
	if err != nil || called {
		t.Fatalf("empty input: err=%v, request sent=%v", err, called)
	}
}

func vecList(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = "[0.5]"
	}
	return strings.Join(items, ",")
}

func dataReply(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = `{"embedding":[0.5]}`
	}
	return `{"data":[` + strings.Join(items, ",") + `]}`
}

func voyageReply(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"embedding":[0.5],"index":%d}`, i)
	}
	return `{"data":[` + strings.Join(items, ",") + `]}`
}

func cohereReply(n int) string {
	return `{"embeddings":{"float":[` + vecList(n) + `]}}`
}
