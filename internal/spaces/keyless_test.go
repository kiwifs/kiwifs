package spaces

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/protoauth"
)

func TestSpaceWithoutApplicableKeysIsLocked(t *testing.T) {
	cfg := minimalCfg()
	cfg.Auth.Type = "perspace"
	cfg.Auth.APIKeys = []config.APIKeyEntry{{Key: "a-key", Space: "a"}}

	filtered := FilterKeysForSpace(cfg, "b")
	if len(filtered.Auth.APIKeys) == 0 {
		t.Fatal("space b got an empty key list, which every checker reads as open")
	}
	if filtered.Auth.APIKeys[0].Key == FilterKeysForSpace(cfg, "c").Auth.APIKeys[0].Key {
		t.Fatal("lock key must not be predictable")
	}

	checker, err := protoauth.New(filtered.Auth)
	if err != nil {
		t.Fatal(err)
	}
	if checker.IsOpen() || checker.Allow("", false) || checker.Allow("a-key", false) {
		t.Fatal("S3/WebDAV checker for a keyless space accepts requests")
	}

	m := NewManager(filtered)
	if err := m.AddSpace("b", t.TempDir(), filtered); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	h := m.Handler()
	for _, bearer := range []string{"", "a-key", "locked"} {
		req := httptest.NewRequest(http.MethodGet, "/api/kiwi/b/tree", nil)
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("GET /api/kiwi/b/tree with bearer %q = %d, want 401", bearer, rec.Code)
		}
	}
}

func TestFilterKeysLeavesZeroKeyPerspaceAlone(t *testing.T) {
	cfg := minimalCfg()
	cfg.Auth.Type = "perspace"
	if got := FilterKeysForSpace(cfg, "b").Auth.APIKeys; len(got) != 0 {
		t.Fatalf("perspace with no keys at all must keep its existing behaviour, got %+v", got)
	}
}
