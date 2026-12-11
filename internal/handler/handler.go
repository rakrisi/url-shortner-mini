package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"path/filepath"
	"time"

	"urlshortener/internal/auth"
	"urlshortener/internal/model"
	"urlshortener/internal/shortcode"
	"urlshortener/internal/store"
)

const maxBody = 1 << 20

type Handler struct {
	store   *store.Store
	auth    *auth.Auth
	baseURL string
	webDir  string
}

func New(st *store.Store, a *auth.Auth, baseURL, webDir string) *Handler {
	return &Handler{
		store:   st,
		auth:    a,
		baseURL: baseURL,
		webDir:  webDir,
	}
}

func (h *Handler) Routes() *http.ServeMux {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /{$}", h.auth.GuardPage(h.home))
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /api/login", h.auth.Login)
	mux.HandleFunc("POST /api/logout", h.auth.Logout)

	mux.HandleFunc("GET /api/links", h.auth.Require(h.listLinks))
	mux.HandleFunc("POST /api/links", h.auth.Require(h.createLink))
	mux.HandleFunc("DELETE /api/links/{code}", h.auth.Require(h.deleteLink))

	static := http.FileServer(http.Dir(filepath.Join(h.webDir, "static")))
	mux.Handle("GET /static/", http.StripPrefix("/static/", static))

	mux.HandleFunc("GET /{code}", h.redirect)

	return mux
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(h.webDir, "app.html"))
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	if h.auth.IsAuthed(r) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.ServeFile(w, r, filepath.Join(h.webDir, "login.html"))
}

func (h *Handler) listLinks(w http.ResponseWriter, r *http.Request) {
	links, err := h.store.List(r.Context())
	if err != nil {
		log.Printf("list links: %v", err)
		writeError(w, http.StatusInternalServerError, "could not load links")
		return
	}

	response := make([]linkResponse, 0, len(links))
	for i := range links {
		response = append(response, h.linkJSON(&links[i]))
	}
	writeJSON(w, http.StatusOK, map[string]any{"links": response})
}

func (h *Handler) createLink(w http.ResponseWriter, r *http.Request) {
	var input model.CreateInput
	if err := decodeJSON(w, r, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	input.Normalize()
	if err := input.Validate(); err != nil {
		var validation *model.ValidationError
		if errors.As(err, &validation) {
			writeJSON(w, http.StatusUnprocessableEntity, map[string]string{
				"error": validation.Message,
				"field": validation.Field,
			})
			return
		}
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}

	link, err := h.insertLink(r.Context(), input)
	switch {
	case errors.Is(err, store.ErrCodeExists):
		writeJSON(w, http.StatusConflict, map[string]string{
			"error": "alias already taken",
			"field": "alias",
		})
		return
	case err != nil:
		log.Printf("create link: %v", err)
		writeError(w, http.StatusInternalServerError, "could not create link")
		return
	}

	writeJSON(w, http.StatusCreated, h.linkJSON(link))
}

func (h *Handler) insertLink(ctx context.Context, input model.CreateInput) (*model.Link, error) {
	if input.Alias != "" {
		return h.store.Create(ctx, input.URL, input.Alias, input.Title)
	}

	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		code, err := shortcode.Generate(model.GeneratedCodeLength)
		if err != nil {
			return nil, err
		}
		link, err := h.store.Create(ctx, input.URL, code, input.Title)
		if errors.Is(err, store.ErrCodeExists) {
			lastErr = err
			continue
		}
		return link, err
	}
	return nil, lastErr
}

func (h *Handler) deleteLink(w http.ResponseWriter, r *http.Request) {
	deleted, err := h.store.Delete(r.Context(), r.PathValue("code"))
	if err != nil {
		log.Printf("delete link: %v", err)
		writeError(w, http.StatusInternalServerError, "could not delete link")
		return
	}
	if !deleted {
		writeError(w, http.StatusNotFound, "link not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) redirect(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if !model.ValidCode(code) {
		http.NotFound(w, r)
		return
	}

	targetURL, err := h.store.Click(r.Context(), code)
	if errors.Is(err, store.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		log.Printf("record click: %v", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, targetURL, http.StatusFound)
}

type linkResponse struct {
	ID            int64      `json:"id"`
	Code          string     `json:"code"`
	ShortURL      string     `json:"short_url"`
	TargetURL     string     `json:"target_url"`
	Title         string     `json:"title"`
	ClickCount    int64      `json:"click_count"`
	LastClickedAt *time.Time `json:"last_clicked_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

func (h *Handler) linkJSON(link *model.Link) linkResponse {
	return linkResponse{
		ID:            link.ID,
		Code:          link.Code,
		ShortURL:      link.ShortURL(h.baseURL),
		TargetURL:     link.TargetURL,
		Title:         link.Title,
		ClickCount:    link.ClickCount,
		LastClickedAt: link.LastClickedAt,
		CreatedAt:     link.CreatedAt,
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value != nil {
		json.NewEncoder(w).Encode(value)
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
