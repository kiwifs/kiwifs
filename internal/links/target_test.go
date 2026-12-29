package links

import (
	"context"
	"encoding/json"
	"os"
	"testing"
)

func TestParseWikiTarget(t *testing.T) {
	// The UI builds in a Docker stage with only ui/ available.
	data, err := os.ReadFile("../../ui/src/test/fixtures/wikiTargets.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Link string
		Want *WikiTarget
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.Link, func(t *testing.T) {
			targets := Extract([]byte(tc.Link))
			if len(targets) != 1 {
				t.Fatalf("expected one target, got %q", targets)
			}
			got, ok := ParseWikiTarget(targets[0])
			if tc.Want == nil {
				if ok {
					t.Fatalf("expected an invalid target, got %+v", got)
				}
			} else if !ok || got != *tc.Want {
				t.Fatalf("got (%+v, %t), want %+v", got, ok, *tc.Want)
			}
		})
	}
}

func TestResolverKeepsQualifiedLinksOutOfLocalPermalinks(t *testing.T) {
	r := NewResolver(func(_ context.Context, visit func(string)) error {
		visit("space:Home/Specs.md")
		return nil
	})
	const src = "[[space:Home/Specs|remote]] [[/space:Home/Specs|local]]"
	const want = "[[space:Home/Specs|remote]] [local](https://wiki.co/page/space:Home/Specs.md)"
	if got := r.Resolve(context.Background(), src, "https://wiki.co"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSpaceTargetDoesNotResolveLocally(t *testing.T) {
	for _, path := range []string{"space:Home/Specs.md", "Archive/space:Home/Specs.md", "Other/space:Home/Specs.md", "Specs.md"} {
		idx := BuildPathIndex([]string{path})
		if got, firm := idx.ResolveLinkFirm("space:Home/Specs#Disk", "Archive/Index.md"); got != "" || firm {
			t.Errorf("matched local %q as (%q, %v)", path, got, firm)
		}
	}
	idx := BuildPathIndex([]string{"space:Home/Specs.md"})
	if got := idx.ResolveLink("/space:Home/Specs", ""); got != "space:Home/Specs.md" {
		t.Errorf("root-relative escape resolved to %q", got)
	}
}

func TestRepairedLocalSpaceLinkWithHeading(t *testing.T) {
	r := NewResolver(func(_ context.Context, visit func(string)) error { visit("space:Home/Specs.md"); return nil })
	const src = "[[/space:Home/Specs#Disk usage|local]] [[space:Home/Specs#Disk usage|remote]]"
	const want = "[local](https://wiki.co/page/space:Home/Specs.md#Disk%20usage) [remote](https://wiki.co/page/Home/Specs.md#Disk%20usage)"
	got := r.ResolveFor(t.Context(), src, "https://wiki.co", nil, func(target WikiTarget) bool { return target.Space == "Home" })
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
