package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"syscall"
	"testing"

	"github.com/kiwifs/kiwifs/internal/storage"
	"github.com/labstack/echo/v4"
)

func TestFileReadsRejectDirectories(t *testing.T) {
	s := buildTestServer(t)
	mustPutFile(t, s, "docs/start.md", "# Start\n\nHello.\n")
	for _, tt := range []struct {
		request string
		status  int
		message string
	}{
		{"file?path=docs", http.StatusNotFound, "not a file"},
		{"file?path=/docs/&metadata_only=true", http.StatusNotFound, "not a file"},
		{"peek?path=docs", http.StatusNotFound, "not a file"},
		{"section?path=docs&heading=Start", http.StatusNotFound, "not a file"},
		{"file?path=docs/start.md/child", http.StatusNotFound, "file not found"},
		{"file?path=docs/missing.md", http.StatusNotFound, "file not found"},
		{"file?path=docs/start.md", http.StatusOK, ""},
		{"tree?path=docs", http.StatusOK, ""},
	} {
		t.Run(tt.request, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/kiwi/"+tt.request, nil)
			rec := httptest.NewRecorder()
			s.echo.ServeHTTP(rec, req)
			if rec.Code != tt.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.status, rec.Body.String())
			}
			if tt.message != "" {
				var body struct {
					Error string `json:"error"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error != tt.message {
					t.Fatalf("body = %s, want error %q", rec.Body.String(), tt.message)
				}
			}
		})
	}
}

type failedFileRead struct {
	storage.Storage
	err error
}

func (s failedFileRead) Read(context.Context, string) ([]byte, error) { return nil, s.err }

func TestFileReadErrorClassification(t *testing.T) {
	for _, tt := range []struct {
		err    error
		status int
	}{
		{syscall.EISDIR, http.StatusNotFound},
		{syscall.ENOTDIR, http.StatusNotFound},
		{os.ErrNotExist, http.StatusNotFound},
		{storage.ErrPathDenied, http.StatusBadRequest},
		{syscall.EIO, http.StatusInternalServerError},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			err := fmt.Errorf("storage read: %w", &os.PathError{Op: "read", Path: "docs", Err: tt.err})
			_, got := readFileOr404(context.Background(), failedFileRead{err: err}, "docs")
			e, ok := got.(*echo.HTTPError)
			if !ok || e.Code != tt.status {
				t.Fatalf("error = %v, want status %d", got, tt.status)
			}
		})
	}
}
