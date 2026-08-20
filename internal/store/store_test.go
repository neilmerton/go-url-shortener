package store

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"testing"
	"time"

	"github.com/joho/godotenv"
)

// testStore returns a Store connected to the DATABASE_URL from the
// environment (or .env), skipping the test if none is configured. Each test
// uses a randomized short code prefix so runs don't collide with each other.
func testStore(t *testing.T) *Store {
	t.Helper()

	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set, skipping store integration tests")
	}

	s, err := New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect to store: %v", err)
	}
	t.Cleanup(s.Close)
	return s
}

func randomCode(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("test%d", rand.Intn(1_000_000_000))
}

func TestCreateAndGetLink(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	code := randomCode(t)

	created, err := s.CreateLink(ctx, code, "https://example.com")
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { cleanupLink(t, s, created.ID) })

	if created.ShortCode != code {
		t.Fatalf("ShortCode = %q, want %q", created.ShortCode, code)
	}

	got, err := s.GetLinkByCode(ctx, code)
	if err != nil {
		t.Fatalf("GetLinkByCode: %v", err)
	}
	if got.LongURL != "https://example.com" {
		t.Fatalf("LongURL = %q, want %q", got.LongURL, "https://example.com")
	}
}

func TestCreateLinkDuplicateCode(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	code := randomCode(t)

	created, err := s.CreateLink(ctx, code, "https://example.com")
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { cleanupLink(t, s, created.ID) })

	_, err = s.CreateLink(ctx, code, "https://example.com/other")
	if err != ErrDuplicateCode {
		t.Fatalf("CreateLink duplicate = %v, want ErrDuplicateCode", err)
	}
}

func TestGetLinkByCodeNotFound(t *testing.T) {
	s := testStore(t)
	_, err := s.GetLinkByCode(context.Background(), "does-not-exist")
	if err != ErrNotFound {
		t.Fatalf("GetLinkByCode = %v, want ErrNotFound", err)
	}
}

func TestRecordClickAndStats(t *testing.T) {
	s := testStore(t)
	ctx := context.Background()
	code := randomCode(t)

	created, err := s.CreateLink(ctx, code, "https://example.com")
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { cleanupLink(t, s, created.ID) })

	statsBefore, err := s.GetLinkStats(ctx, code)
	if err != nil {
		t.Fatalf("GetLinkStats before clicks: %v", err)
	}
	if statsBefore.ClickCount != 0 || statsBefore.LastClickedAt != nil {
		t.Fatalf("expected zero clicks before recording, got %+v", statsBefore)
	}

	if err := s.RecordClick(ctx, created.ID, "https://ref.example.com", "test-agent"); err != nil {
		t.Fatalf("RecordClick: %v", err)
	}

	statsAfter, err := s.GetLinkStats(ctx, code)
	if err != nil {
		t.Fatalf("GetLinkStats after click: %v", err)
	}
	if statsAfter.ClickCount != 1 {
		t.Fatalf("ClickCount = %d, want 1", statsAfter.ClickCount)
	}
	if statsAfter.LastClickedAt == nil {
		t.Fatalf("LastClickedAt is nil, want a timestamp")
	}
	if time.Since(*statsAfter.LastClickedAt) > time.Minute {
		t.Fatalf("LastClickedAt looks stale: %v", statsAfter.LastClickedAt)
	}
}

func TestGetLinkStatsNotFound(t *testing.T) {
	s := testStore(t)
	_, err := s.GetLinkStats(context.Background(), "does-not-exist")
	if err != ErrNotFound {
		t.Fatalf("GetLinkStats = %v, want ErrNotFound", err)
	}
}

func cleanupLink(t *testing.T, s *Store, id int64) {
	t.Helper()
	if _, err := s.pool.Exec(context.Background(), `DELETE FROM links WHERE id = $1`, id); err != nil {
		t.Logf("cleanup link %d: %v", id, err)
	}
}
