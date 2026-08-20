// Package httpapi wires the shortener and store packages to HTTP handlers.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/neilmerton/go-url-shortener/internal/shortener"
	"github.com/neilmerton/go-url-shortener/internal/store"
)

const maxGenerateAttempts = 5

type Server struct {
	store   *store.Store
	baseURL string
}

func NewRouter(s *store.Store, baseURL string) http.Handler {
	srv := &Server{store: s, baseURL: strings.TrimRight(baseURL, "/")}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(10 * time.Second))

	r.Get("/healthz", srv.handleHealthz)
	r.Post("/api/links", srv.handleCreateLink)
	r.Get("/api/links/{code}", srv.handleGetLinkStats)
	r.Get("/{code}", srv.handleRedirect)

	return r
}

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	w.WriteHeader(http.StatusOK)
}

type createLinkRequest struct {
	URL        string `json:"url"`
	CustomCode string `json:"custom_code"`
}

type linkResponse struct {
	ShortCode string    `json:"short_code"`
	ShortURL  string    `json:"short_url"`
	LongURL   string    `json:"long_url"`
	CreatedAt time.Time `json:"created_at"`
}

func (s *Server) handleCreateLink(w http.ResponseWriter, r *http.Request) {
	var req createLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	if err := shortener.ValidateURL(req.URL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var link store.Link
	if req.CustomCode != "" {
		if err := shortener.ValidateAlias(req.CustomCode); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		l, err := s.store.CreateLink(r.Context(), req.CustomCode, req.URL)
		if err != nil {
			if errors.Is(err, store.ErrDuplicateCode) {
				writeError(w, http.StatusConflict, "custom_code is already taken")
				return
			}
			log.Printf("create link: %v", err)
			writeError(w, http.StatusInternalServerError, "failed to create link")
			return
		}
		link = l
	} else {
		l, err := s.createLinkWithGeneratedCode(r.Context(), req.URL)
		if err != nil {
			log.Printf("create link: %v", err)
			writeError(w, http.StatusInternalServerError, "failed to create link")
			return
		}
		link = l
	}

	writeJSON(w, http.StatusCreated, linkResponse{
		ShortCode: link.ShortCode,
		ShortURL:  s.baseURL + "/" + link.ShortCode,
		LongURL:   link.LongURL,
		CreatedAt: link.CreatedAt,
	})
}

// createLinkWithGeneratedCode retries a handful of times on random short
// code collisions, which are rare given the code space but possible.
func (s *Server) createLinkWithGeneratedCode(ctx context.Context, longURL string) (store.Link, error) {
	var lastErr error
	for attempt := 0; attempt < maxGenerateAttempts; attempt++ {
		code, err := shortener.GenerateCode()
		if err != nil {
			return store.Link{}, err
		}

		link, err := s.store.CreateLink(ctx, code, longURL)
		if err == nil {
			return link, nil
		}
		if !errors.Is(err, store.ErrDuplicateCode) {
			return store.Link{}, err
		}
		lastErr = err
	}
	return store.Link{}, lastErr
}

func (s *Server) handleRedirect(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	link, err := s.store.GetLinkByCode(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "short link not found")
			return
		}
		log.Printf("get link: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to look up link")
		return
	}

	if err := s.store.RecordClick(r.Context(), link.ID, r.Referer(), r.UserAgent()); err != nil {
		log.Printf("record click: %v", err)
	}

	http.Redirect(w, r, link.LongURL, http.StatusFound)
}

type linkStatsResponse struct {
	ShortCode     string     `json:"short_code"`
	LongURL       string     `json:"long_url"`
	CreatedAt     time.Time  `json:"created_at"`
	ClickCount    int64      `json:"click_count"`
	LastClickedAt *time.Time `json:"last_clicked_at"`
}

func (s *Server) handleGetLinkStats(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	stats, err := s.store.GetLinkStats(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "short link not found")
			return
		}
		log.Printf("get link stats: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to look up link")
		return
	}

	writeJSON(w, http.StatusOK, linkStatsResponse{
		ShortCode:     stats.ShortCode,
		LongURL:       stats.LongURL,
		CreatedAt:     stats.CreatedAt,
		ClickCount:    stats.ClickCount,
		LastClickedAt: stats.LastClickedAt,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
