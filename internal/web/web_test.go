package web

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"

	"github.com/neilmerton/go-url-shortener/internal/store"
)

// testRouter builds a router with only the web routes mounted, backed by a
// real store connection, plus a deleteLink func for test cleanup.
func testRouter(t *testing.T) (http.Handler, func(code string)) {
	t.Helper()

	_ = godotenv.Load("../../.env")
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set, skipping web integration tests")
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

	r := chi.NewRouter()
	Mount(r, s, "http://localhost:8080")
	return r, deleteLink
}

func randomAlias(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("web-test-%d", rand.Intn(1_000_000_000))
}

func TestHandleIndex(t *testing.T) {
	router, _ := testRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if !strings.Contains(rec.Body.String(), `hx-post="/links"`) {
		t.Fatalf("expected form markup in response body, got: %s", rec.Body.String())
	}
}

func TestHandleCreateLinkFormValid(t *testing.T) {
	router, deleteLink := testRouter(t)
	alias := randomAlias(t)

	form := url.Values{"url": {"https://example.com/some-page"}, "custom_code": {alias}}
	req := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	t.Cleanup(func() { deleteLink(alias) })

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Short link created") {
		t.Fatalf("expected result banner in response body, got: %s", body)
	}
	if !strings.Contains(body, "row-"+alias) {
		t.Fatalf("expected new row for %q in response body, got: %s", alias, body)
	}
}

func TestHandleCreateLinkFormInvalidURL(t *testing.T) {
	router, _ := testRouter(t)

	form := url.Values{"url": {"not-a-url"}}
	req := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `class="banner error"`) {
		t.Fatalf("expected error banner in response body, got: %s", body)
	}
	if strings.Contains(body, "Short link created") {
		t.Fatalf("did not expect a result banner for an invalid submission, got: %s", body)
	}
}

func TestHandleRefreshRow(t *testing.T) {
	router, deleteLink := testRouter(t)
	alias := randomAlias(t)

	form := url.Values{"url": {"https://example.com"}, "custom_code": {alias}}
	createReq := httptest.NewRequest(http.MethodPost, "/links", strings.NewReader(form.Encode()))
	createReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	t.Cleanup(func() { deleteLink(alias) })

	if createRec.Code != http.StatusOK {
		t.Fatalf("create status = %d, want %d, body=%s", createRec.Code, http.StatusOK, createRec.Body.String())
	}

	req := httptest.NewRequest(http.MethodGet, "/links/"+alias+"/refresh", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body=%s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "row-"+alias) {
		t.Fatalf("expected row markup for %q, got: %s", alias, rec.Body.String())
	}
}

func TestHandleRefreshRowNotFound(t *testing.T) {
	router, _ := testRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/links/does-not-exist/refresh", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
}
