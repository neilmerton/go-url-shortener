package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/neilmerton/go-url-shortener/internal/store"
)

// testRouter builds a router backed by a real store connection, and returns
// a cleanup func that deletes a link by its short code so tests don't leave
// rows behind across runs.
func testRouter(t *testing.T) (http.Handler, func(code string)) {
	t.Helper()

	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set, skipping httpapi integration tests")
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

	cleanup := func(code string) {
		if _, err := pool.Exec(context.Background(), `DELETE FROM links WHERE short_code = $1`, code); err != nil {
			t.Logf("cleanup code %q: %v", code, err)
		}
	}

	return NewRouter(s, "http://localhost:8080"), cleanup
}

func TestHealthz(t *testing.T) {
	router, _ := testRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestCreateLinkAndRedirect(t *testing.T) {
	router, cleanup := testRouter(t)

	body, _ := json.Marshal(map[string]string{"url": "https://example.com/some-page"})
	req := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body=%s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var created linkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	if created.ShortCode == "" {
		t.Fatalf("expected a short_code in response, got %+v", created)
	}
	t.Cleanup(func() { cleanup(created.ShortCode) })

	redirectReq := httptest.NewRequest(http.MethodGet, "/"+created.ShortCode, nil)
	redirectRec := httptest.NewRecorder()
	router.ServeHTTP(redirectRec, redirectReq)

	if redirectRec.Code != http.StatusFound {
		t.Fatalf("redirect status = %d, want %d", redirectRec.Code, http.StatusFound)
	}
	if got := redirectRec.Header().Get("Location"); got != "https://example.com/some-page" {
		t.Fatalf("Location = %q, want %q", got, "https://example.com/some-page")
	}

	statsReq := httptest.NewRequest(http.MethodGet, "/api/links/"+created.ShortCode, nil)
	statsRec := httptest.NewRecorder()
	router.ServeHTTP(statsRec, statsReq)

	if statsRec.Code != http.StatusOK {
		t.Fatalf("stats status = %d, want %d, body=%s", statsRec.Code, http.StatusOK, statsRec.Body.String())
	}

	var stats linkStatsResponse
	if err := json.Unmarshal(statsRec.Body.Bytes(), &stats); err != nil {
		t.Fatalf("decode stats response: %v", err)
	}
	if stats.ClickCount != 1 {
		t.Fatalf("ClickCount = %d, want 1", stats.ClickCount)
	}
}

func TestCreateLinkInvalidURL(t *testing.T) {
	router, _ := testRouter(t)

	body, _ := json.Marshal(map[string]string{"url": "not-a-url"})
	req := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestCreateLinkDuplicateCustomCode(t *testing.T) {
	router, cleanup := testRouter(t)

	body, _ := json.Marshal(map[string]string{"url": "https://example.com", "custom_code": "dup-code-test"})

	req1 := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusCreated {
		t.Fatalf("first create status = %d, want %d, body=%s", rec1.Code, http.StatusCreated, rec1.Body.String())
	}
	t.Cleanup(func() { cleanup("dup-code-test") })

	req2 := httptest.NewRequest(http.MethodPost, "/api/links", bytes.NewReader(body))
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("second create status = %d, want %d", rec2.Code, http.StatusConflict)
	}
}

func TestRedirectNotFound(t *testing.T) {
	router, _ := testRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/does-not-exist-code", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
