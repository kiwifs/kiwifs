package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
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

func TestFixBrokenLeavesSpaceTargetsAlone(t *testing.T) {
	s, root := buildTestServerWithRoot(t)
	mustPutFile(t, s, "Specs.md", "# Local specs\n")
	// The uppercase prefix is a local link. Repairing it must leave the
	// lower-case qualifier and its alias intact, even on the same line.
	const untouched = "[[space:Home/Specs#Disk|remote]] [[space:Home/../Specs]]"
	mustPutFile(t, s, "page.md", "[[Space:Home/Specs]] "+untouched+"\n")

	rec := postJSON(t, s, "/api/kiwi/refactor/fix-broken", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("fix-broken: %d %s", rec.Code, rec.Body.String())
	}
	var result struct{ Fixes []fixResult }
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Fixes) != 1 || result.Fixes[0].OldTarget != "Space:Home/Specs" {
		t.Fatalf("expected only the local fix, got %s", rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "page.md"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "[[Specs]] " + untouched + "\n"; string(got) != want {
		t.Fatalf("page.md = %q, want %q", got, want)
	}
}

func TestFixBrokenEscapesLiteralSpaceDirectory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not permit colons in directory names")
	}
	s, root := buildTestServerWithRoot(t)
	mustPutFile(t, s, "space:Home/Specs.md", "# Local\n")
	mustPutFile(t, s, "page.md", "[[old/Specs#Disk|details]] [[space:Home/Specs]]\n")
	rec := postJSON(t, s, "/api/kiwi/refactor/fix-broken", `{}`)
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(root, "page.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "[[/space:Home/Specs#Disk|details]] [[space:Home/Specs]]\n" {
		t.Fatalf("got %q", got)
	}
}
