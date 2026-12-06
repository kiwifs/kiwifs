package embed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
)

func TestOllamaReportsUsage(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int64
		reported bool
	}{
		{
			name:     "prompt_eval_count",
			body:     `{"model":"nomic-embed-text","embeddings":[[0.1,0.2],[0.3,0.4]],"prompt_eval_count":14}`,
			want:     14,
			reported: true,
		},
		{
			name:     "zero prompt_eval_count",
			body:     `{"model":"nomic-embed-text","embeddings":[[0.1,0.2]],"prompt_eval_count":0}`,
			want:     0,
			reported: true,
		},
		{
			name:     "omitted prompt_eval_count",
			body:     `{"model":"nomic-embed-text","embeddings":[[0.1,0.2]]}`,
			want:     0,
			reported: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/api/embed" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			e, err := NewOllama(srv.URL, "nomic-embed-text", 2)
			if err != nil {
				t.Fatal(err)
			}
			var u Usage
			if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err != nil {
				t.Fatal(err)
			}
			if n, ok := u.InputTokens(); n != tc.want || ok != tc.reported {
				t.Fatalf("InputTokens() = %d, %v; want %d, %v", n, ok, tc.want, tc.reported)
			}
		})
	}
}

func TestOllamaErrorReportsNoUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
	}))
	defer srv.Close()

	e, err := NewOllama(srv.URL, "missing", 2)
	if err != nil {
		t.Fatal(err)
	}
	var u Usage
	if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err == nil {
		t.Fatal("want error on 404")
	}
	if _, ok := u.InputTokens(); ok {
		t.Fatal("failed call must not report usage")
	}
}

func TestCohereReportsUsage(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int64
		reported bool
	}{
		{
			name:     "billed_units input_tokens",
			body:     `{"id":"emb-1","embeddings":{"float":[[0.1,0.2],[0.3,0.4]]},"meta":{"api_version":{"version":"2"},"billed_units":{"input_tokens":19}}}`,
			want:     19,
			reported: true,
		},
		{
			name:     "whole float input_tokens",
			body:     `{"id":"emb-2","embeddings":{"float":[[0.1,0.2]]},"meta":{"billed_units":{"input_tokens":7.0}}}`,
			want:     7,
			reported: true,
		},
		{
			name:     "meta without billed_units",
			body:     `{"id":"emb-3","embeddings":{"float":[[0.1,0.2]]},"meta":{"api_version":{"version":"2"}}}`,
			want:     0,
			reported: false,
		},
		{
			name:     "no meta",
			body:     `{"embeddings":{"float":[[0.1,0.2]]}}`,
			want:     0,
			reported: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v2/embed" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			e, err := NewCohere("key", "embed-v4.0", srv.URL, 2)
			if err != nil {
				t.Fatal(err)
			}
			var u Usage
			if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err != nil {
				t.Fatal(err)
			}
			if n, ok := u.InputTokens(); n != tc.want || ok != tc.reported {
				t.Fatalf("InputTokens() = %d, %v; want %d, %v", n, ok, tc.want, tc.reported)
			}
		})
	}
}

func TestCohereErrorReportsNoUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"overloaded"}`, http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	e, err := NewCohere("key", "embed-v4.0", srv.URL, 2)
	if err != nil {
		t.Fatal(err)
	}
	var u Usage
	if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err == nil {
		t.Fatal("want error on 503")
	}
	if _, ok := u.InputTokens(); ok {
		t.Fatal("failed call must not report usage")
	}
}

func TestVoyageReportsUsage(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int64
		reported bool
	}{
		{
			name:     "usage total_tokens",
			body:     `{"object":"list","data":[{"object":"embedding","embedding":[0.1,0.2],"index":0},{"object":"embedding","embedding":[0.3,0.4],"index":1}],"model":"voyage-4","usage":{"total_tokens":23}}`,
			want:     23,
			reported: true,
		},
		{
			name:     "zero total_tokens",
			body:     `{"data":[{"embedding":[0.1,0.2],"index":0}],"usage":{"total_tokens":0}}`,
			want:     0,
			reported: true,
		},
		{
			name:     "no usage",
			body:     `{"data":[{"embedding":[0.1,0.2],"index":0}]}`,
			want:     0,
			reported: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/embeddings" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			e, err := NewVoyage("key", "voyage-4", srv.URL, 2)
			if err != nil {
				t.Fatal(err)
			}
			var u Usage
			if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err != nil {
				t.Fatal(err)
			}
			if n, ok := u.InputTokens(); n != tc.want || ok != tc.reported {
				t.Fatalf("InputTokens() = %d, %v; want %d, %v", n, ok, tc.want, tc.reported)
			}
		})
	}
}

func TestVoyageErrorReportsNoUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"detail":"rate limited"}`, http.StatusTooManyRequests)
	}))
	defer srv.Close()

	e, err := NewVoyage("key", "voyage-4", srv.URL, 2)
	if err != nil {
		t.Fatal(err)
	}
	var u Usage
	if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"hello"}); err == nil {
		t.Fatal("want error on 429")
	}
	if _, ok := u.InputTokens(); ok {
		t.Fatal("failed call must not report usage")
	}
}

type fakeBedrockInvoker struct {
	responses []string
	failAt    int
	calls     int
}

func (f *fakeBedrockInvoker) InvokeModel(_ context.Context, _ *bedrockruntime.InvokeModelInput, _ ...func(*bedrockruntime.Options)) (*bedrockruntime.InvokeModelOutput, error) {
	idx := f.calls
	f.calls++
	if f.failAt > 0 && f.calls == f.failAt {
		return nil, errors.New("throttled")
	}
	return &bedrockruntime.InvokeModelOutput{Body: []byte(f.responses[idx])}, nil
}

func TestBedrockReportsUsage(t *testing.T) {
	t.Run("titan accumulates inputTextTokenCount", func(t *testing.T) {
		e := &Bedrock{
			client: &fakeBedrockInvoker{responses: []string{
				`{"embedding":[0.1,0.2],"inputTextTokenCount":5}`,
				`{"embedding":[0.3,0.4],"inputTextTokenCount":8}`,
			}},
			model: "amazon.titan-embed-text-v2:0",
			dims:  2,
		}
		var u Usage
		vecs, err := e.Embed(WithUsage(context.Background(), &u), []string{"first", "second"})
		if err != nil {
			t.Fatal(err)
		}
		if len(vecs) != 2 {
			t.Fatalf("got %d vectors, want 2", len(vecs))
		}
		if n, ok := u.InputTokens(); n != 13 || !ok {
			t.Fatalf("InputTokens() = %d, %v; want 13, true", n, ok)
		}
	})

	t.Run("titan omitted inputTextTokenCount", func(t *testing.T) {
		e := &Bedrock{
			client: &fakeBedrockInvoker{responses: []string{`{"embedding":[0.1,0.2]}`}},
			model:  "amazon.titan-embed-text-v2:0",
			dims:   2,
		}
		var u Usage
		if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"first"}); err != nil {
			t.Fatal(err)
		}
		if n, ok := u.InputTokens(); n != 0 || ok {
			t.Fatalf("InputTokens() = %d, %v; want 0, false", n, ok)
		}
	})

	t.Run("titan partial failure reports no usage", func(t *testing.T) {
		e := &Bedrock{
			client: &fakeBedrockInvoker{
				responses: []string{`{"embedding":[0.1,0.2],"inputTextTokenCount":5}`},
				failAt:    2,
			},
			model: "amazon.titan-embed-text-v2:0",
			dims:  2,
		}
		var u Usage
		if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"first", "second"}); err == nil {
			t.Fatal("want error on second text")
		}
		if _, ok := u.InputTokens(); ok {
			t.Fatal("failed multi-text call must not report partial usage")
		}
	})

	t.Run("cohere on bedrock billed_units input_tokens", func(t *testing.T) {
		e := &Bedrock{
			client: &fakeBedrockInvoker{responses: []string{
				`{"id":"c1","embeddings":[[0.1,0.2],[0.3,0.4]],"response_type":"embeddings_floats","meta":{"api_version":{"version":"1"},"billed_units":{"input_tokens":11}}}`,
			}},
			model: "cohere.embed-english-v3",
			dims:  2,
		}
		var u Usage
		vecs, err := e.Embed(WithUsage(context.Background(), &u), []string{"a", "b"})
		if err != nil {
			t.Fatal(err)
		}
		if len(vecs) != 2 {
			t.Fatalf("got %d vectors, want 2", len(vecs))
		}
		if n, ok := u.InputTokens(); n != 11 || !ok {
			t.Fatalf("InputTokens() = %d, %v; want 11, true", n, ok)
		}
	})

	t.Run("cohere on bedrock omitted meta", func(t *testing.T) {
		e := &Bedrock{
			client: &fakeBedrockInvoker{responses: []string{`{"embeddings":[[0.1,0.2]]}`}},
			model:  "cohere.embed-english-v3",
			dims:   2,
		}
		var u Usage
		if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"a"}); err != nil {
			t.Fatal(err)
		}
		if n, ok := u.InputTokens(); n != 0 || ok {
			t.Fatalf("InputTokens() = %d, %v; want 0, false", n, ok)
		}
	})
}

func TestVertexReportsUsage(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		want     int64
		reported bool
	}{
		{
			name:     "sums prediction statistics token_count",
			body:     `{"predictions":[{"embeddings":{"values":[0.1,0.2],"statistics":{"truncated":false,"token_count":6}}},{"embeddings":{"values":[0.3,0.4],"statistics":{"truncated":false,"token_count":9.0}}}]}`,
			want:     15,
			reported: true,
		},
		{
			name:     "omitted statistics",
			body:     `{"predictions":[{"embeddings":{"values":[0.1,0.2]}}]}`,
			want:     0,
			reported: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/projects/proj/locations/us-central1/publishers/google/models/text-embedding-004:predict" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()

			e := &Vertex{
				client:   srv.Client(),
				baseURL:  srv.URL,
				project:  "proj",
				location: "us-central1",
				model:    "text-embedding-004",
				dims:     2,
			}
			var u Usage
			if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"a", "b"}); err != nil {
				t.Fatal(err)
			}
			if n, ok := u.InputTokens(); n != tc.want || ok != tc.reported {
				t.Fatalf("InputTokens() = %d, %v; want %d, %v", n, ok, tc.want, tc.reported)
			}
		})
	}
}

func TestVertexErrorReportsNoUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"message":"unavailable"}}`, http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	e := &Vertex{
		client:   srv.Client(),
		baseURL:  srv.URL,
		project:  "proj",
		location: "us-central1",
		model:    "text-embedding-004",
		dims:     2,
	}
	var u Usage
	if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"a"}); err == nil {
		t.Fatal("want error on 503")
	}
	if _, ok := u.InputTokens(); ok {
		t.Fatal("failed call must not report usage")
	}
}
