package mcpserver

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestRemoteBackendDraftEscapesPathsAndNormalizesETag(t *testing.T) {
	const (
		wantDraftID = "draft/id#1"
		wantPath    = "notes/My Doc #1 & Notes %20.md"
	)

	var seenRequests []*http.Request
	r := NewRemoteBackend("http://kiwifs.test", "secret", "")
	r.client = &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			seenRequests = append(seenRequests, req)
			switch {
			case req.Method == http.MethodGet && strings.HasSuffix(req.URL.EscapedPath(), "/file"):
				hdr := make(http.Header)
				hdr.Set("ETag", `"etag-123"`)
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     hdr,
					Body:       io.NopCloser(strings.NewReader("# Hello\n")),
				}, nil
			case req.Method == http.MethodPut && strings.HasSuffix(req.URL.EscapedPath(), "/file"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"etag":"etag-456"}`)),
				}, nil
			case req.Method == http.MethodGet && strings.HasSuffix(req.URL.EscapedPath(), "/diff"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"diff":"diff --git"}`)),
				}, nil
			case req.Method == http.MethodPost && strings.HasSuffix(req.URL.EscapedPath(), "/merge"):
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": []string{"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"status":"merged"}`)),
				}, nil
			case req.Method == http.MethodDelete:
				return &http.Response{
					StatusCode: http.StatusNoContent,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			default:
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("not found")),
				}, nil
			}
		}),
	}

	ctx := context.Background()

	content, etag, err := r.DraftRead(ctx, wantDraftID, wantPath)
	if err != nil {
		t.Fatalf("DraftRead failed: %v", err)
	}
	if content != "# Hello\n" {
		t.Fatalf("content = %q, want %q", content, "# Hello\n")
	}
	if etag != "etag-123" {
		t.Fatalf("etag = %q, want unquoted %q", etag, "etag-123")
	}

	writeETag, err := r.DraftWrite(ctx, wantDraftID, wantPath, "# Updated\n", "agent")
	if err != nil {
		t.Fatalf("DraftWrite failed: %v", err)
	}
	if writeETag != "etag-456" {
		t.Fatalf("write etag = %q, want %q", writeETag, "etag-456")
	}

	diff, err := r.DraftDiff(ctx, wantDraftID)
	if err != nil {
		t.Fatalf("DraftDiff failed: %v", err)
	}
	if diff != "diff --git" {
		t.Fatalf("diff = %q, want %q", diff, "diff --git")
	}

	if err := r.DraftMerge(ctx, wantDraftID); err != nil {
		t.Fatalf("DraftMerge failed: %v", err)
	}
	if err := r.DraftDiscard(ctx, wantDraftID); err != nil {
		t.Fatalf("DraftDiscard failed: %v", err)
	}

	if len(seenRequests) != 5 {
		t.Fatalf("expected 5 requests, got %d", len(seenRequests))
	}
	for i, req := range seenRequests[:2] {
		if got := req.URL.Query().Get("path"); got != wantPath {
			t.Fatalf("request %d query path = %q, want %q (raw URL: %s)", i, got, wantPath, req.URL.String())
		}
	}
	wantEscapedID := "draft%2Fid%231"
	for i, req := range seenRequests {
		if !strings.Contains(req.URL.EscapedPath(), "/drafts/"+wantEscapedID) {
			t.Fatalf("request %d escaped path = %q, want segment %q", i, req.URL.EscapedPath(), wantEscapedID)
		}
	}
}
