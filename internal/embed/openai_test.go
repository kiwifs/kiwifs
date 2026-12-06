package embed

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAIReportsUsage(t *testing.T) {
	cases := []struct {
		name     string
		usage    string
		want     int64
		reported bool
	}{
		{"prompt tokens", `,"usage":{"prompt_tokens":12,"total_tokens":12}`, 12, true},
		{"total tokens only", `,"usage":{"total_tokens":9}`, 9, true},
		{"no usage", ``, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/embeddings" {
					http.NotFound(w, r)
					return
				}
				fmt.Fprintf(w, `{"data":[{"embedding":[0.1,0.2]},{"embedding":[0.3,0.4]}]%s}`, tc.usage)
			}))
			defer srv.Close()

			e, err := NewOpenAI("key", "test-model", srv.URL, 2)
			if err != nil {
				t.Fatal(err)
			}
			var u Usage
			vecs, err := e.Embed(WithUsage(context.Background(), &u), []string{"a", "b"})
			if err != nil {
				t.Fatal(err)
			}
			if len(vecs) != 2 {
				t.Fatalf("got %d vectors, want 2", len(vecs))
			}
			if n, ok := u.InputTokens(); n != tc.want || ok != tc.reported {
				t.Fatalf("InputTokens() = %d, %v; want %d, %v", n, ok, tc.want, tc.reported)
			}
		})
	}
}

func TestOpenAIErrorReportsNoUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"overloaded"}`, http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	e, err := NewOpenAI("key", "test-model", srv.URL, 2)
	if err != nil {
		t.Fatal(err)
	}
	var u Usage
	if _, err := e.Embed(WithUsage(context.Background(), &u), []string{"a"}); err == nil {
		t.Fatal("want an error for a 503")
	}
	if _, ok := u.InputTokens(); ok {
		t.Fatal("a failed call must not report usage")
	}
}
