package spaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/kiwifs/kiwifs/internal/config"
	"github.com/kiwifs/kiwifs/internal/janitor"
)

func TestScheduledJanitorUsesLocalLinks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := NewManager(nil)
		t.Cleanup(func() { m.Close() })
		cfg := minimalCfg()
		cfg.Search.Engine = "sqlite"
		cfg.Auth = config.AuthConfig{Type: "apikey", APIKey: "reader"}
		cfg.Janitor.StartupScan = true
		root := t.TempDir()
		for path, content := range map[string]string{
			"index.md":  "[[Linked]] [[Missing]] [[space:Lab/Specs#Disk|details]] [[space:Lab/../Specs]]",
			"Linked.md": "# Linked",
			"Alone.md":  "# Alone",
		} {
			if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := m.AddSpace("Home", root, cfg); err != nil {
			t.Fatal(err)
		}
		home, _ := m.GetSpace("Home")
		sched := home.Stack.JanitorSched
		// Advance through the startup jitter without waiting on the wall clock.
		sched.Start(t.Context())
		defer sched.Stop()
		time.Sleep(time.Minute)
		synctest.Wait()
		result := sched.LastResult()
		if result == nil || result.Scanned != 3 {
			t.Fatalf("expected a scheduled scan of three pages, got %+v", result)
		}
		var orphans, broken []string
		for _, issue := range result.Issues {
			switch issue.Kind {
			case janitor.IssueOrphan:
				orphans = append(orphans, issue.Path)
			case janitor.IssueBrokenLink:
				broken = append(broken, issue.Related...)
			}
		}
		if !slices.Equal(orphans, []string{"Alone.md"}) {
			t.Errorf("scheduled orphans = %v, want only Alone.md", orphans)
		}
		slices.Sort(broken)
		if want := []string{"Missing", "space:Lab/../Specs"}; !slices.Equal(broken, want) {
			t.Errorf("scheduled broken links = %v, want %v", broken, want)
		}
	})
}

func TestJanitorChecksCrossSpaceLinksPerReader(t *testing.T) {
	_, h := linkFixture(t)
	for _, key := range []string{"all", "lab", "all"} {
		var result janitor.ScanResult
		if err := json.Unmarshal([]byte(linkRequest(t, h, key, "Lab/janitor", "")), &result); err != nil {
			t.Fatal(err)
		}
		var broken []string
		for _, issue := range result.Issues {
			if issue.Kind == janitor.IssueBrokenLink && issue.Path == "team/Index.md" {
				broken = append(broken, issue.Related...)
			}
		}
		if !slices.Contains(broken, "space:Home/Specs") {
			t.Errorf("%s: missing target was not flagged: %v", key, broken)
		}
		if got, want := slices.Contains(broken, "space:Home/team/Specs#Disk"), key == "lab"; got != want {
			t.Errorf("%s: protected target broken = %v, want %v", key, got, want)
		}
	}
}
