package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/kiwifs/kiwifs/internal/versioning"
)

func TestTimelineAndVelocity_NonASCIIPath(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	s, root := buildTestServerWithRoot(t)
	g, err := versioning.NewGit(root)
	if err != nil {
		t.Fatal(err)
	}
	const path = "日本/café.md"
	if err := os.MkdirAll(filepath.Join(root, "日本"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, path), []byte("body\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := g.Commit(context.Background(), path, "alice", "add page"); err != nil {
		t.Fatal(err)
	}

	get := func(endpoint string, out any) {
		t.Helper()
		target := "/api/kiwi/" + endpoint + "?path_prefix=" + url.QueryEscape("日本/")
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d: %s", endpoint, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}

	var timeline timelineResponse
	get("timeline", &timeline)
	if len(timeline.Events) != 1 || timeline.Events[0].Path != path {
		t.Errorf("timeline events = %+v, want %s", timeline.Events, path)
	}

	var velocity struct {
		HotSpots  []velocityHotSpot  `json:"hot_spots"`
		ColdSpots []velocityColdSpot `json:"cold_spots"`
	}
	get("velocity", &velocity)
	if len(velocity.HotSpots) != 1 || velocity.HotSpots[0].Path != path {
		t.Errorf("hot spots = %+v, want %s", velocity.HotSpots, path)
	}
	if len(velocity.ColdSpots) != 0 {
		t.Errorf("cold spots = %+v, want none", velocity.ColdSpots)
	}
}

func TestVelocity_RenamedPage(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	s, root := buildTestServerWithRoot(t)
	g, err := versioning.NewGit(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes/old.md"), []byte("one\ntwo\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := g.Commit(ctx, "notes/old.md", "alice", "add page"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "notes/old.md"), filepath.Join(root, "notes/new.md")); err != nil {
		t.Fatal(err)
	}
	if err := g.BulkCommit(ctx, []string{"notes/old.md", "notes/new.md"}, "bob", "rename page"); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/kiwi/velocity?path_prefix=notes/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("velocity: %d: %s", rec.Code, rec.Body.String())
	}
	var velocity struct {
		HotSpots  []velocityHotSpot  `json:"hot_spots"`
		ColdSpots []velocityColdSpot `json:"cold_spots"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &velocity); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range velocity.HotSpots {
		if h.Path == "notes/new.md" {
			found = true
		} else if h.Path != "notes/old.md" {
			t.Errorf("unexpected hot spot path %q", h.Path)
		}
	}
	if !found {
		t.Errorf("hot spots = %+v, want notes/new.md", velocity.HotSpots)
	}
	if len(velocity.ColdSpots) != 0 {
		t.Errorf("cold spots = %+v, want none", velocity.ColdSpots)
	}
}

func TestGitLog_PipeInActor(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	s, root := buildTestServerWithRoot(t)
	g, err := versioning.NewGit(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, actor := range []string{"Ann | Ops", "Ann | Dev"} {
		if err := os.WriteFile(filepath.Join(root, "notes/a.md"), []byte(actor+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := g.Commit(context.Background(), "notes/a.md", actor, actor+": notes/a.md"); err != nil {
			t.Fatal(err)
		}
	}

	get := func(t *testing.T, target string, out any) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d: %s", target, rec.Code, rec.Body.String())
		}
		if err := json.Unmarshal(rec.Body.Bytes(), out); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("changes", func(t *testing.T) {
		var resp changesResponse
		get(t, "/api/kiwi/changes", &resp)
		want := []string{"Ann | Dev", "Ann | Ops"} // newest first
		if len(resp.Changes) != len(want) {
			t.Fatalf("changes = %+v, want %d", resp.Changes, len(want))
		}
		for i, c := range resp.Changes {
			ts, err := time.Parse(time.RFC3339, c.Timestamp)
			if c.Actor != want[i] || c.Path != "notes/a.md" || err != nil || time.Since(ts) > time.Hour {
				t.Errorf("change %d = %+v, want actor %q, path notes/a.md and a current timestamp", i, c, want[i])
			}
		}
	})

	t.Run("timeline", func(t *testing.T) {
		var resp timelineResponse
		get(t, "/api/kiwi/timeline?actor="+url.QueryEscape("Ann | Ops"), &resp)
		if len(resp.Events) != 1 || resp.Events[0].Actor != "Ann | Ops" || resp.Events[0].Message != "Ann | Ops: notes/a.md" {
			t.Errorf("events = %+v, want the one commit by Ann | Ops", resp.Events)
		}
	})

	t.Run("velocity", func(t *testing.T) {
		var resp velocityResponse
		get(t, "/api/kiwi/velocity?path_prefix=notes/", &resp)
		if len(resp.HotSpots) != 1 || resp.HotSpots[0].Path != "notes/a.md" || resp.HotSpots[0].Authors != 2 {
			t.Errorf("hot spots = %+v, want notes/a.md with 2 authors", resp.HotSpots)
		}
		if len(resp.SingleAuthorPages) != 0 {
			t.Errorf("single author pages = %v, want none", resp.SingleAuthorPages)
		}
		// Both edits are from today, so the page is a burst.
		if len(resp.Bursts) != 1 || resp.Bursts[0].Path != "notes/a.md" {
			t.Errorf("bursts = %+v, want notes/a.md", resp.Bursts)
		}
	})
}
