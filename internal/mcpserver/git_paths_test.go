package mcpserver

import (
	"context"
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
	ctx := context.Background()
	b, root := setupTestBackend(t)
	defer b.Close()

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
	if err := g.Commit(ctx, path, "alice", "add page"); err != nil {
		t.Fatal(err)
	}

	tl, err := b.Timeline(ctx, 10, 0, "", "", "日本/")
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Events) != 1 || tl.Events[0].Path != path {
		t.Errorf("timeline events = %+v, want %s", tl.Events, path)
	}

	v, err := b.Velocity(ctx, "30d", 10, "日本/")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.HotSpots) != 1 || v.HotSpots[0].Path != path {
		t.Errorf("hot spots = %+v, want %s", v.HotSpots, path)
	}
}

func TestVelocity_RenamedPage(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	ctx := context.Background()
	b, root := setupTestBackend(t)
	defer b.Close()

	g, err := versioning.NewGit(root)
	if err != nil {
		t.Fatal(err)
	}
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

	v, err := b.Velocity(ctx, "30d", 10, "notes/")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, h := range v.HotSpots {
		if h.Path == "notes/new.md" {
			found = true
		} else if h.Path != "notes/old.md" {
			t.Errorf("unexpected hot spot path %q", h.Path)
		}
	}
	if !found {
		t.Errorf("hot spots = %+v, want notes/new.md", v.HotSpots)
	}
	if len(v.ColdSpots) != 0 {
		t.Errorf("cold spots = %+v, want none", v.ColdSpots)
	}
}

func TestGitLog_PipeInActor(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not in PATH")
	}
	ctx := context.Background()
	b, root := setupTestBackend(t)
	defer b.Close()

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
		if err := g.Commit(ctx, "notes/a.md", actor, actor+": notes/a.md"); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("changes", func(t *testing.T) {
		res, err := b.Changes(ctx, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"Ann | Dev", "Ann | Ops"} // newest first
		if len(res.Changes) != len(want) {
			t.Fatalf("changes = %+v, want %d", res.Changes, len(want))
		}
		for i, c := range res.Changes {
			ts, err := time.Parse(time.RFC3339, c.Timestamp)
			if c.Actor != want[i] || c.Path != "notes/a.md" || err != nil || time.Since(ts) > time.Hour {
				t.Errorf("change %d = %+v, want actor %q, path notes/a.md and a current timestamp", i, c, want[i])
			}
		}
	})

	t.Run("timeline", func(t *testing.T) {
		tl, err := b.Timeline(ctx, 10, 0, "Ann | Ops", "", "")
		if err != nil {
			t.Fatal(err)
		}
		if len(tl.Events) != 1 || tl.Events[0].Actor != "Ann | Ops" || tl.Events[0].Message != "Ann | Ops: notes/a.md" {
			t.Errorf("events = %+v, want the one commit by Ann | Ops", tl.Events)
		}
	})

	t.Run("velocity", func(t *testing.T) {
		v, err := b.Velocity(ctx, "30d", 10, "notes/")
		if err != nil {
			t.Fatal(err)
		}
		if len(v.HotSpots) != 1 || v.HotSpots[0].Path != "notes/a.md" || v.HotSpots[0].Authors != 2 {
			t.Errorf("hot spots = %+v, want notes/a.md with 2 authors", v.HotSpots)
		}
		if len(v.SingleAuthorPages) != 0 {
			t.Errorf("single author pages = %v, want none", v.SingleAuthorPages)
		}
		// Both edits are from today, so the page is a burst.
		if len(v.Bursts) != 1 || v.Bursts[0].Path != "notes/a.md" {
			t.Errorf("bursts = %+v, want notes/a.md", v.Bursts)
		}
	})
}
