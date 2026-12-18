package pipeline

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/kiwifs/kiwifs/internal/events"
	"github.com/kiwifs/kiwifs/internal/versioning"
)

func noEvent(t *testing.T, ch chan events.Message) {
	t.Helper()
	select {
	case msg := <-ch:
		t.Fatalf("unexpected event: %s", msg.Data)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestWriteLeadingSlashUsesOneSpelling(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	g, err := versioning.NewGit(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, _, hub, _ := newTrashPipeline(t, g)
	p.Root = dir
	p.Versioner = g
	ch, err := hub.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Unsubscribe(ch)

	res, err := p.Write(context.Background(), "/probes/x.md", []byte("# x\n"), "alice")
	if err != nil {
		t.Fatal(err)
	}
	if res.Path != "probes/x.md" {
		t.Errorf("result path = %q, want probes/x.md", res.Path)
	}
	if ev := nextEvent(t, ch); ev.Path != "probes/x.md" {
		t.Errorf("event path = %q, want probes/x.md", ev.Path)
	}
	p.Observe(context.Background(), "probes/x.md", []byte("# x\n"), "watcher")
	noEvent(t, ch)

	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--", "probes/x.md").CombinedOutput()
	if err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if strings.TrimSpace(string(out)) != "" {
		t.Fatalf("probes/x.md not committed: %s", out)
	}
}

func TestIdenticalWriteIsNoop(t *testing.T) {
	p, _, hub, _ := newTrashPipeline(t, versioning.NewNoop())
	ctx := context.Background()
	ch, err := hub.Subscribe()
	if err != nil {
		t.Fatal(err)
	}
	defer hub.Unsubscribe(ch)

	first, err := p.Write(ctx, "probes/x.md", []byte("same"), "alice")
	if err != nil {
		t.Fatal(err)
	}
	nextEvent(t, ch)
	for i := 0; i < 2; i++ {
		res, err := p.Write(ctx, "/probes/x.md", []byte("same"), "alice")
		if err != nil {
			t.Fatal(err)
		}
		if res.ETag != first.ETag {
			t.Fatalf("etag changed: %s vs %s", res.ETag, first.ETag)
		}
	}
	p.Observe(ctx, "probes/x.md", []byte("same"), "watcher")
	noEvent(t, ch)

	if _, err := p.Write(ctx, "probes/x.md", []byte("different"), "alice"); err != nil {
		t.Fatal(err)
	}
	if ev := nextEvent(t, ch); ev.Op != "write" || ev.ETag == first.ETag {
		t.Fatalf("changed content: got %+v", ev)
	}

	// A delete forgets the etag, so recreating the old content is a real write.
	if err := p.Delete(ctx, "probes/x.md", "alice"); err != nil {
		t.Fatal(err)
	}
	nextEvent(t, ch)
	if _, err := p.Write(ctx, "probes/x.md", []byte("different"), "alice"); err != nil {
		t.Fatal(err)
	}
	if ev := nextEvent(t, ch); ev.Op != "write" {
		t.Fatalf("recreate after delete: got %+v", ev)
	}
}
