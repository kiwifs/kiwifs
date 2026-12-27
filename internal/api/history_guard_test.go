package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistoryEndpointsRefuseInternalPathsAndOptionRefs(t *testing.T) {
	s, dir := buildTestServerWithGit(t)
	if err := os.MkdirAll(filepath.Join(dir, ".kiwi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".kiwi", "config.toml"), []byte("api_key = 'hunter2'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git := exec.Command("git", "add", "-f", ".kiwi/config.toml")
	git.Dir = dir
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git add: %v %s", err, out)
	}
	git = exec.Command("git", "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "config")
	git.Dir = dir
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git commit: %v %s", err, out)
	}
	if _, err := s.pipe.Write(context.Background(), "notes/a.md", []byte("# A\n"), "t"); err != nil {
		t.Fatal(err)
	}
	pwned := filepath.Join(t.TempDir(), "pwned")

	get := func(target string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, req)
		return rec
	}
	for _, target := range []string{
		"/api/kiwi/version?path=.kiwi/config.toml&version=HEAD",
		"/api/kiwi/versions?path=.kiwi/config.toml",
		"/api/kiwi/blame?path=.kiwi/config.toml",
		"/api/kiwi/diff?path=.kiwi/config.toml&from=HEAD&to=HEAD",
		"/api/kiwi/diff?path=notes/a.md&from=" + url.QueryEscape("--output="+pwned) + "&to=HEAD",
		"/api/kiwi/diff?path=notes/a.md&granularity=word&from=" + url.QueryEscape("--output="+pwned) + "&to=HEAD",
		"/api/kiwi/version?path=notes/a.md&version=" + url.QueryEscape("--output="+pwned),
	} {
		rec := get(target)
		if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "hunter2") {
			t.Errorf("GET %s: status %d: %s", target, rec.Code, rec.Body.String())
		}
	}
	if _, err := os.Stat(pwned); err == nil {
		t.Fatal("a version ref was passed to git as an option")
	}
	if rec := get("/api/kiwi/version?path=notes/a.md&version=HEAD"); rec.Code != http.StatusOK {
		t.Errorf("a normal version read failed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestRawRefusesSymlinksOutOfRoot(t *testing.T) {
	s, dir := buildTestServerWithRoot(t)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("hunter2"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "leak.txt")); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/raw/leak.txt", nil)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "hunter2") {
		t.Fatalf("/raw followed a symlink out of root: %d %s", rec.Code, rec.Body.String())
	}
}
