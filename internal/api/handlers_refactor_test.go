package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestFixBrokenKeepsHeadingAnchor(t *testing.T) {
	s, root := buildTestServerWithRoot(t)
	mustPutFile(t, s, "prefix-sum.md", "# Prefix sum\n")
	mustPutFile(t, s, "arch.md", "# Arch\n")
	mustPutFile(t, s, "server.md", "# Server\n")
	mustPutFile(t, s, "page.md", "[[06-prefix-sum#Setup]] [[06-prefix-sum#Usage|usage]] [[arch#Client/Server]] [[#Here]]\n")

	if rec := postJSON(t, s, "/api/kiwi/refactor/fix-broken", `{}`); rec.Code != http.StatusOK {
		t.Fatalf("fix-broken: %d %s", rec.Code, rec.Body.String())
	}

	got, err := os.ReadFile(filepath.Join(root, "page.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "[[prefix-sum#Setup]] [[prefix-sum#Usage|usage]] [[arch#Client/Server]] [[#Here]]\n"
	if string(got) != want {
		t.Fatalf("page.md = %q, want %q", got, want)
	}
}
