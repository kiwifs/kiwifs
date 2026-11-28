package api

import (
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
)

func TestMetadataSavesAreCommitted(t *testing.T) {
	s, root := buildTestServerWithGit(t)

	do := func(method, target, body string) {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Actor", "alice")
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, target, rec.Code, rec.Body.String())
		}
	}
	gitOut := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}

	do(http.MethodPut, "/api/kiwi/workflows/review", `{"states":[{"name":"todo"},{"name":"done","terminal":true}],"transitions":[{"from":"todo","to":"done"}]}`)
	do(http.MethodPut, "/api/kiwi/views/open", `{"query":"TABLE FROM \"\"","layout":"table"}`)
	do(http.MethodPut, "/api/kiwi/schemas/task", `{"type":"object"}`)

	tracked := gitOut("ls-files", ".kiwi")
	for _, want := range []string{".kiwi/workflows/review.json", ".kiwi/views/open.json", ".kiwi/schemas/task.json"} {
		if !strings.Contains(tracked, want) {
			t.Errorf("%s not committed; tracked:\n%s", want, tracked)
		}
	}
	if author := gitOut("log", "-1", "--format=%an"); author != "alice" {
		t.Errorf("last commit author = %q, want alice", author)
	}

	do(http.MethodDelete, "/api/kiwi/workflows/review", "")
	do(http.MethodDelete, "/api/kiwi/views/open", "")
	tracked = gitOut("ls-files", ".kiwi")
	if strings.Contains(tracked, "review.json") || strings.Contains(tracked, "open.json") {
		t.Errorf("deletes not committed; tracked:\n%s", tracked)
	}
	if status := gitOut("status", "--porcelain", "--untracked-files=no"); status != "" {
		t.Errorf("worktree dirty after metadata writes:\n%s", status)
	}
}
