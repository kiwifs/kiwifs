package claims

import (
	"context"
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestClaimAndRelease(t *testing.T) {
	db := testDB(t)
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	c, err := s.Claim(ctx, "tasks/fix-bug.md", "agent-A", 30*time.Minute)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if c.ClaimedBy != "agent-A" {
		t.Fatalf("expected agent-A, got %s", c.ClaimedBy)
	}

	_, err = s.Claim(ctx, "tasks/fix-bug.md", "agent-B", 30*time.Minute)
	if err != ErrAlreadyClaimed {
		t.Fatalf("expected ErrAlreadyClaimed, got %v", err)
	}

	// Same agent can renew
	c2, err := s.Claim(ctx, "tasks/fix-bug.md", "agent-A", 1*time.Hour)
	if err != nil {
		t.Fatalf("renew: %v", err)
	}
	if c2.ClaimedBy != "agent-A" {
		t.Fatalf("expected agent-A on renew, got %s", c2.ClaimedBy)
	}

	if err := s.Release(ctx, "tasks/fix-bug.md", "agent-A"); err != nil {
		t.Fatalf("release: %v", err)
	}

	// Now agent-B can claim
	c3, err := s.Claim(ctx, "tasks/fix-bug.md", "agent-B", 30*time.Minute)
	if err != nil {
		t.Fatalf("claim after release: %v", err)
	}
	if c3.ClaimedBy != "agent-B" {
		t.Fatalf("expected agent-B, got %s", c3.ClaimedBy)
	}
}

func TestReleaseWrongHolder(t *testing.T) {
	db := testDB(t)
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_, _ = s.Claim(ctx, "tasks/t.md", "agent-A", 30*time.Minute)
	if err := s.Release(ctx, "tasks/t.md", "agent-B"); err != ErrNotHolder {
		t.Fatalf("expected ErrNotHolder, got %v", err)
	}
}

func TestListActive(t *testing.T) {
	db := testDB(t)
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	_, _ = s.Claim(ctx, "tasks/a.md", "agent-A", 30*time.Minute)
	_, _ = s.Claim(ctx, "tasks/b.md", "agent-B", 30*time.Minute)

	active, err := s.ListActive(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(active) != 2 {
		t.Fatalf("expected 2 active claims, got %d", len(active))
	}
}

func TestExpireStale(t *testing.T) {
	db := testDB(t)
	s, err := NewStore(db)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	// Claim with very short lease (must cross a second boundary for RFC3339)
	_, _ = s.Claim(ctx, "tasks/expired.md", "agent-A", 1*time.Second)
	time.Sleep(2 * time.Second)

	n, err := s.ExpireStale(ctx)
	if err != nil {
		t.Fatalf("expire: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected 1 expired, got %d", n)
	}

	// agent-B can now claim
	c, err := s.Claim(ctx, "tasks/expired.md", "agent-B", 30*time.Minute)
	if err != nil {
		t.Fatalf("claim after expiry: %v", err)
	}
	if c.ClaimedBy != "agent-B" {
		t.Fatalf("expected agent-B, got %s", c.ClaimedBy)
	}
}

func TestRenameSwapChainAndSelf(t *testing.T) {
	ctx := context.Background()

	t.Run("swap preserves both active claims", func(t *testing.T) {
		s, err := NewStore(testDB(t))
		if err != nil {
			t.Fatal(err)
		}
		ca, err := s.Claim(ctx, "a.md", "agent-A", 30*time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		cb, err := s.Claim(ctx, "b.md", "agent-B", 2*time.Hour)
		if err != nil {
			t.Fatal(err)
		}

		if err := s.Rename(ctx, map[string]string{
			"a.md": "b.md",
			"b.md": "a.md",
		}); err != nil {
			t.Fatalf("rename swap: %v", err)
		}

		gotA, err := s.ActiveClaim(ctx, "a.md")
		if err != nil || gotA == nil || gotA.ClaimedBy != "agent-B" {
			t.Fatalf("a.md after swap = %+v, err=%v", gotA, err)
		}
		if !gotA.ExpiresAt.Equal(cb.ExpiresAt.Truncate(time.Second)) {
			t.Fatalf("a.md expires_at = %v, want %v", gotA.ExpiresAt, cb.ExpiresAt.Truncate(time.Second))
		}
		gotB, err := s.ActiveClaim(ctx, "b.md")
		if err != nil || gotB == nil || gotB.ClaimedBy != "agent-A" {
			t.Fatalf("b.md after swap = %+v, err=%v", gotB, err)
		}
		if !gotB.ExpiresAt.Equal(ca.ExpiresAt.Truncate(time.Second)) {
			t.Fatalf("b.md expires_at = %v, want %v", gotB.ExpiresAt, ca.ExpiresAt.Truncate(time.Second))
		}
	})

	t.Run("chain moves all active claims deterministically", func(t *testing.T) {
		for iter := 0; iter < 20; iter++ {
			s, err := NewStore(testDB(t))
			if err != nil {
				t.Fatal(err)
			}
			for path, holder := range map[string]string{
				"a.md": "agent-A",
				"b.md": "agent-B",
				"c.md": "agent-C",
			} {
				if _, err := s.Claim(ctx, path, holder, time.Hour); err != nil {
					t.Fatal(err)
				}
			}

			if err := s.Rename(ctx, map[string]string{
				"a.md": "b.md",
				"b.md": "c.md",
				"c.md": "d.md",
			}); err != nil {
				t.Fatalf("iter %d rename chain: %v", iter, err)
			}

			if c, err := s.ActiveClaim(ctx, "a.md"); err != nil || c != nil {
				t.Fatalf("iter %d a.md should be unclaimed, got %+v err=%v", iter, c, err)
			}
			for path, want := range map[string]string{
				"b.md": "agent-A",
				"c.md": "agent-B",
				"d.md": "agent-C",
			} {
				got, err := s.ActiveClaim(ctx, path)
				if err != nil || got == nil || got.ClaimedBy != want {
					t.Fatalf("iter %d %s = %+v (err=%v), want %s", iter, path, got, err, want)
				}
			}
		}
	})

	t.Run("self rename preserves active claim", func(t *testing.T) {
		s, err := NewStore(testDB(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.Claim(ctx, "same.md", "agent-A", time.Hour); err != nil {
			t.Fatal(err)
		}
		if err := s.Rename(ctx, map[string]string{"same.md": "same.md"}); err != nil {
			t.Fatalf("self rename: %v", err)
		}
		got, err := s.ActiveClaim(ctx, "same.md")
		if err != nil || got == nil || got.ClaimedBy != "agent-A" {
			t.Fatalf("same.md after self rename = %+v, err=%v", got, err)
		}
	})

	t.Run("move into dropped path keeps incoming claim", func(t *testing.T) {
		for iter := 0; iter < 20; iter++ {
			s, err := NewStore(testDB(t))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.Claim(ctx, "a.md", "agent-A", time.Hour); err != nil {
				t.Fatal(err)
			}
			if _, err := s.Claim(ctx, "b.md", "agent-B", time.Hour); err != nil {
				t.Fatal(err)
			}
			if err := s.Rename(ctx, map[string]string{
				"a.md": "b.md",
				"b.md": "",
			}); err != nil {
				t.Fatalf("iter %d rename into dropped path: %v", iter, err)
			}
			if c, err := s.ActiveClaim(ctx, "a.md"); err != nil || c != nil {
				t.Fatalf("iter %d a.md should be unclaimed, got %+v err=%v", iter, c, err)
			}
			got, err := s.ActiveClaim(ctx, "b.md")
			if err != nil || got == nil || got.ClaimedBy != "agent-A" {
				t.Fatalf("iter %d b.md = %+v (err=%v), want agent-A", iter, got, err)
			}
		}
	})

	t.Run("stale destination cleared, active destination kept, expired source dropped", func(t *testing.T) {
		s, err := NewStore(testDB(t))
		if err != nil {
			t.Fatal(err)
		}
		past := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO claims (path, claimed_by, claimed_at, expires_at) VALUES (?, ?, ?, ?)`,
			"stale-dst.md", "agent-old", past, past); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO claims (path, claimed_by, claimed_at, expires_at) VALUES (?, ?, ?, ?)`,
			"expired-src.md", "agent-old", past, past); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Claim(ctx, "src1.md", "agent-A", time.Hour); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Claim(ctx, "src2.md", "agent-A", time.Hour); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Claim(ctx, "busy-dst.md", "agent-B", time.Hour); err != nil {
			t.Fatal(err)
		}

		if err := s.Rename(ctx, map[string]string{
			"src1.md":        "stale-dst.md",
			"src2.md":        "busy-dst.md",
			"expired-src.md": "clean-dst.md",
		}); err != nil {
			t.Fatalf("rename: %v", err)
		}

		gotStale, err := s.ActiveClaim(ctx, "stale-dst.md")
		if err != nil || gotStale == nil || gotStale.ClaimedBy != "agent-A" {
			t.Fatalf("stale-dst.md = %+v, err=%v", gotStale, err)
		}
		gotBusy, err := s.ActiveClaim(ctx, "busy-dst.md")
		if err != nil || gotBusy == nil || gotBusy.ClaimedBy != "agent-B" {
			t.Fatalf("busy-dst.md = %+v, err=%v", gotBusy, err)
		}
		var expiredRows int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM claims WHERE path IN ('expired-src.md', 'clean-dst.md')`).Scan(&expiredRows); err != nil {
			t.Fatal(err)
		}
		if expiredRows != 0 {
			t.Fatalf("expected expired source claim to be dropped, found %d rows", expiredRows)
		}
	})
}
