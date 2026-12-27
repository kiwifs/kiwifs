package mcpserver

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLocalAggregateRejectsSQLInFields(t *testing.T) {
	b, _ := setupTestBackend(t)
	ctx := context.Background()
	if _, err := b.WriteFile(ctx, "a.md", "---\nstatus: active\n---\n# A\n", "test", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.WriteFile(ctx, "b.md", "---\nstatus: draft\n---\n# B\n", "test", ""); err != nil {
		t.Fatal(err)
	}

	groups, err := b.Aggregate(ctx, "status", "count",
		`status = 'x\' UNION SELECT name, 1 FROM sqlite_master --'`, "")
	if dump := fmt.Sprint(groups); strings.Contains(dump, "file_meta") || strings.Contains(dump, "sqlite_") {
		t.Fatalf("where leaked schema: %v (err %v)", groups, err)
	}

	if _, err := b.Aggregate(ctx, "status') FROM sqlite_master --", "count", "", ""); err == nil {
		t.Fatal("group_by with SQL should be rejected")
	}
	if _, err := b.Aggregate(ctx, "status", "max:x') FROM sqlite_master --", "", ""); err == nil {
		t.Fatal("calc field with SQL should be rejected")
	}
	if _, err := b.Aggregate(ctx, "status", "count) FROM sqlite_master --:x", "", ""); err == nil {
		t.Fatal("unknown calc function should be rejected")
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		groups, err = b.Aggregate(ctx, "status", "count", `status = "active"`, "")
		if err != nil {
			t.Fatal(err)
		}
		if len(groups) > 0 || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(groups) != 1 || groups["active"] == nil {
		t.Fatalf("where status = active should leave one group, got %v", groups)
	}
}
