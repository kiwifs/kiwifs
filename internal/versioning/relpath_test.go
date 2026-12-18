package versioning

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestRelPath(t *testing.T) {
	for _, tt := range []struct{ in, want string }{
		{"/notes/a.md", "notes/a.md"},
		{"notes/a.md", "notes/a.md"},
		{"//notes//a.md", "notes/a.md"},
		{"/../a.md", "a.md"},
		{`notes\a.md`, "notes/a.md"},
		{"/", ""},
		{"", ""},
	} {
		if got := RelPath(tt.in); got != tt.want {
			t.Errorf("RelPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func gitClean(t *testing.T, dir, name string) bool {
	t.Helper()
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain", "--", name).CombinedOutput()
	if err != nil {
		t.Fatalf("git status %s: %v\n%s", name, err, out)
	}
	return strings.TrimSpace(string(out)) == ""
}

func TestGit_CommitLeadingSlash(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	g, err := NewGit(dir)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	writeRoot(t, dir, "probes/x.md", "one")
	if err := g.Commit(ctx, "/probes/x.md", "tester", "write"); err != nil {
		t.Fatalf("Commit with leading slash: %v", err)
	}
	if !gitClean(t, dir, "probes/x.md") {
		t.Fatal("probes/x.md not committed")
	}
	versions, err := g.Log(ctx, "/probes/x.md")
	if err != nil || len(versions) == 0 {
		t.Fatalf("Log with leading slash: %v, %d versions", err, len(versions))
	}
}

func TestAsyncGit_MixedSpellingsInOneBatch(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	g, err := NewGit(dir)
	if err != nil {
		t.Fatal(err)
	}
	ag := NewAsyncGit(g, WithBatchWindow(time.Hour))
	ctx := context.Background()
	writeRoot(t, dir, "a.md", "a")
	writeRoot(t, dir, "b.md", "b")
	_ = ag.Commit(ctx, "/a.md", "tester", "write a")
	_ = ag.Commit(ctx, "b.md", "tester", "write b")
	if err := ag.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.md", "b.md"} {
		if !gitClean(t, dir, name) {
			t.Errorf("%s not committed", name)
		}
	}
}

func TestAsyncGit_FailedPathDoesNotPoisonBatch(t *testing.T) {
	requireGit(t)
	dir := t.TempDir()
	g, err := NewGit(dir)
	if err != nil {
		t.Fatal(err)
	}
	writeRoot(t, dir, ".gitignore", "ignored.md\n")
	if err := g.Commit(context.Background(), ".gitignore", "tester", "ignore"); err != nil {
		t.Fatal(err)
	}
	ag := NewAsyncGit(g, WithBatchWindow(50*time.Millisecond))
	ctx := context.Background()

	writeRoot(t, dir, "good.md", "good")
	writeRoot(t, dir, "ignored.md", "git add refuses this")
	_ = ag.Commit(ctx, "good.md", "tester", "write good")
	_ = ag.Commit(ctx, "ignored.md", "tester", "write ignored")
	time.Sleep(300 * time.Millisecond)

	writeRoot(t, dir, "later.md", "later")
	_ = ag.Commit(ctx, "later.md", "tester", "write later")
	if err := ag.Close(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"good.md", "later.md"} {
		if !gitClean(t, dir, name) {
			t.Errorf("%s not committed after a failing path shared its batch", name)
		}
	}
}
