package linksvc

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/neilmerton/go-url-shortener/internal/shortener"
	"github.com/neilmerton/go-url-shortener/internal/store"
)

// testStore returns a Store connected to DATABASE_URL, plus a deleteLink
// func for tests to clean up rows they create. Skips if DATABASE_URL isn't
// configured.
func testStore(t *testing.T) (*store.Store, func(code string)) {
	t.Helper()

	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set, skipping linksvc integration tests")
	}

	s, err := store.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect to store: %v", err)
	}
	t.Cleanup(s.Close)

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect cleanup pool: %v", err)
	}
	t.Cleanup(pool.Close)

	deleteLink := func(code string) {
		if _, err := pool.Exec(context.Background(), `DELETE FROM links WHERE short_code = $1`, code); err != nil {
			t.Logf("cleanup code %q: %v", code, err)
		}
	}

	return s, deleteLink
}

func randomAlias(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("linksvc-test-%d", rand.Intn(1_000_000_000))
}

func TestCreateLinkGeneratedCode(t *testing.T) {
	s, deleteLink := testStore(t)
	ctx := context.Background()

	link, err := CreateLink(ctx, s, "https://example.com", "")
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { deleteLink(link.ShortCode) })

	if link.ShortCode == "" {
		t.Fatalf("expected a generated short code, got empty string")
	}
}

func TestCreateLinkCustomAlias(t *testing.T) {
	s, deleteLink := testStore(t)
	ctx := context.Background()
	alias := randomAlias(t)

	link, err := CreateLink(ctx, s, "https://example.com", alias)
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { deleteLink(link.ShortCode) })

	if link.ShortCode != alias {
		t.Fatalf("ShortCode = %q, want %q", link.ShortCode, alias)
	}
}

func TestCreateLinkDuplicateAlias(t *testing.T) {
	s, deleteLink := testStore(t)
	ctx := context.Background()
	alias := randomAlias(t)

	link, err := CreateLink(ctx, s, "https://example.com", alias)
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	t.Cleanup(func() { deleteLink(link.ShortCode) })

	_, err = CreateLink(ctx, s, "https://example.com/other", alias)
	if !errors.Is(err, store.ErrDuplicateCode) {
		t.Fatalf("CreateLink duplicate alias = %v, want ErrDuplicateCode", err)
	}
}

func TestCreateLinkInvalidURL(t *testing.T) {
	s, _ := testStore(t)
	ctx := context.Background()

	_, err := CreateLink(ctx, s, "not-a-url", "")
	if !errors.Is(err, shortener.ErrInvalidURL) {
		t.Fatalf("CreateLink invalid URL = %v, want ErrInvalidURL", err)
	}
}

func TestCreateLinkInvalidAlias(t *testing.T) {
	s, _ := testStore(t)
	ctx := context.Background()

	_, err := CreateLink(ctx, s, "https://example.com", "a")
	if !errors.Is(err, shortener.ErrInvalidAlias) {
		t.Fatalf("CreateLink invalid alias = %v, want ErrInvalidAlias", err)
	}
}
