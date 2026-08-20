// Package web serves the htmx-driven browser UI on top of the same store
// and linksvc packages the JSON API (internal/httpapi) uses.
package web

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/neilmerton/go-url-shortener/internal/linksvc"
	"github.com/neilmerton/go-url-shortener/internal/shortener"
	"github.com/neilmerton/go-url-shortener/internal/store"
)

type handler struct {
	store   *store.Store
	baseURL string
}

// Mount registers the web UI routes and static asset handler onto r.
func Mount(r chi.Router, s *store.Store, baseURL string) {
	h := &handler{store: s, baseURL: strings.TrimRight(baseURL, "/")}

	r.Get("/", h.handleIndex)
	r.Post("/links", h.handleCreateLinkForm)
	r.Get("/links/{code}/refresh", h.handleRefreshRow)
	r.Handle("/static/*", staticHandler())
}

type contentData struct {
	Error  string
	Result *linkView
	Links  []store.LinkStats
}

type linkView struct {
	ShortCode string
	ShortURL  string
	LongURL   string
}

func (h *handler) handleIndex(w http.ResponseWriter, r *http.Request) {
	links, err := h.store.ListLinks(r.Context())
	if err != nil {
		log.Printf("list links: %v", err)
		http.Error(w, "failed to load links", http.StatusInternalServerError)
		return
	}

	renderHTML(w, http.StatusOK, "layout.html", contentData{Links: links})
}

func (h *handler) handleCreateLinkForm(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form submission", http.StatusBadRequest)
		return
	}

	data := contentData{}

	link, err := linksvc.CreateLink(r.Context(), h.store, r.FormValue("url"), r.FormValue("custom_code"))
	switch {
	case err == nil:
		data.Result = &linkView{
			ShortCode: link.ShortCode,
			ShortURL:  h.baseURL + "/" + link.ShortCode,
			LongURL:   link.LongURL,
		}
	case errors.Is(err, shortener.ErrInvalidURL), errors.Is(err, shortener.ErrInvalidAlias):
		data.Error = err.Error()
	case errors.Is(err, store.ErrDuplicateCode):
		data.Error = "that custom alias is already taken"
	default:
		log.Printf("create link: %v", err)
		data.Error = "something went wrong creating that link"
	}

	links, err := h.store.ListLinks(r.Context())
	if err != nil {
		log.Printf("list links: %v", err)
		http.Error(w, "failed to load links", http.StatusInternalServerError)
		return
	}
	data.Links = links

	renderHTML(w, http.StatusOK, "content", data)
}

func (h *handler) handleRefreshRow(w http.ResponseWriter, r *http.Request) {
	code := chi.URLParam(r, "code")

	stats, err := h.store.GetLinkStats(r.Context(), code)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "link not found", http.StatusNotFound)
			return
		}
		log.Printf("get link stats: %v", err)
		http.Error(w, "failed to load link", http.StatusInternalServerError)
		return
	}

	renderHTML(w, http.StatusOK, "row", stats)
}

func renderHTML(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		log.Printf("render template %q: %v", name, err)
	}
}
