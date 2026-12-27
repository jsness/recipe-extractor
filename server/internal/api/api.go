package api

import (
	"errors"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/internal/frontend"
	"github.com/jsness/recipe-extractor/server/store"
)

type Config struct {
	FrontendDevProxyURL string
	PublicBaseURL       string
}

type Handler struct {
	cfg           Config
	app           *core.App
	logger        *log.Logger
	publicBaseURL url.URL
}

func NewHandler(cfg Config, app *core.App, logger *log.Logger) *Handler {
	return &Handler{
		cfg: cfg, app: app, logger: logger,
		publicBaseURL: parsePublicBaseURL(cfg.PublicBaseURL, logger),
	}
}

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Use(sharedRecipePageHeaders)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/weekly-plans/{week}", h.handleWeeklyPlan)
		r.Put("/weekly-plans/{week}", h.handleWeeklyPlan)

		r.Get("/profiles", h.handleListProfiles)
		r.Post("/profiles", h.handleCreateProfile)
		r.Get("/archived-snapshot", h.handleGetArchivedSnapshot)
		r.Post("/recipes", h.handleCreateRecipe)
		r.Get("/recipes", h.handleListRecipes)
		r.Get("/recipes/search", h.handleSearchRecipes)
		r.Get("/recipes/{id}", h.handleGetRecipe)
		r.Delete("/recipes/{id}", h.handleDeleteRecipe)
		r.Patch("/recipes/{id}/reminder", h.handleUpdateRecipeReminder)
		r.Get("/recipes/{id}/share", h.handleRecipeShare)
		r.Put("/recipes/{id}/share", h.handleRecipeShare)
		r.Post("/recipes/{id}/share", h.handleRecipeShare)
		r.Delete("/recipes/{id}/share", h.handleRecipeShare)
		r.Post("/recipes/{id}/copy", h.handleCopyRecipe)
		r.Get("/recipe-extractions/{id}", h.handleGetRecipeExtraction)
	})
	r.Route("/api/public", func(r chi.Router) {
		r.Get("/recipes/{shareID}", h.handleGetSharedRecipe)
	})

	if h.cfg.FrontendDevProxyURL != "" {
		proxy, err := newFrontendDevProxy(h.cfg.FrontendDevProxyURL)
		if err != nil {
			h.logger.Printf("frontend dev proxy disabled: %v", err)
		} else {
			h.logger.Printf("proxying frontend requests to %s", h.cfg.FrontendDevProxyURL)
			r.Handle("/*", proxy)
			return r
		}
	}

	// Serve embedded frontend (SPA). Falls back to index.html for client-side routing.
	// Skipped gracefully if no frontend is embedded (local dev uses Vite on :5173).
	if _, err := frontend.FS.Open("dist/index.html"); err == nil {
		distFS, _ := fs.Sub(frontend.FS, "dist")
		fileServer := http.FileServer(http.FS(distFS))
		r.Handle("/*", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := strings.TrimPrefix(r.URL.Path, "/")
			if path == "" {
				path = "index.html"
			}
			if _, err := distFS.Open(path); err != nil {
				r.URL.Path = "/"
			}
			fileServer.ServeHTTP(w, r)
		}))
	}

	return r
}

func newFrontendDevProxy(rawURL string) (http.Handler, error) {
	target, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	originalDirector := proxy.Director
	proxy.Director = func(req *http.Request) {
		originalDirector(req)
		req.Host = target.Host
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		http.Error(w, "frontend dev server unavailable", http.StatusBadGateway)
	}

	return proxy, nil
}

func (h *Handler) handleCreateRecipe(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}

	var req createRecipeRequest
	if err := decodeJSON(r, &req); err != nil || req.URL == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	extraction, err := h.app.CreateRecipeExtraction(r.Context(), profileID, req.URL)
	if err != nil {
		if errors.Is(err, core.ErrRecipeAlreadyExtracted) || errors.Is(err, core.ErrRecipeExtractionInProgress) {
			msg := "This URL has already been extracted."
			if errors.Is(err, core.ErrRecipeExtractionInProgress) {
				msg = "This URL is already being extracted."
			}
			writeJSON(w, http.StatusConflict, map[string]string{"error": msg})
			return
		}
		h.logger.Printf("create extraction: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusAccepted, createRecipeResponse{
		ExtractionID: extraction.ID,
		Status:       extraction.Status,
	})
}

func (h *Handler) handleGetArchivedSnapshot(w http.ResponseWriter, r *http.Request) {
	sourceURL := strings.TrimSpace(r.URL.Query().Get("url"))
	if sourceURL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL is required."})
		return
	}
	if _, err := url.ParseRequestURI(sourceURL); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL must be valid."})
		return
	}

	snapshot, err := h.app.FindArchivedSnapshot(r.Context(), sourceURL)
	if err != nil {
		h.logger.Printf("lookup archived snapshot for %s: %v", sourceURL, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if snapshot == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "No archived snapshot found for this URL."})
		return
	}

	writeJSON(w, http.StatusOK, archivedSnapshotResponse{
		ArchivedURL: snapshot.URL,
		Timestamp:   snapshot.Timestamp,
	})
}

func summarizeRecipe(r store.RecipeSummary) recipeSummaryResponse {
	return recipeSummaryResponse{
		ID: r.ID, Title: r.Title, CreatedAt: r.CreatedAt,
		OriginalServings: core.DetectedServings(r.Yield), Reminder: r.Reminder,
	}
}

func (h *Handler) handleListRecipes(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}

	recipes, err := h.app.ListRecipes(r.Context(), profileID)
	if err != nil {
		h.logger.Printf("list recipes: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	resp := make([]recipeSummaryResponse, len(recipes))
	for i, r := range recipes {
		resp[i] = summarizeRecipe(r)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleGetRecipe(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	detail, err := h.app.GetRecipe(r.Context(), profileID, id)
	if err != nil {
		if core.IsNotFound(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.logger.Printf("get recipe %s: %v", id, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, newRecipeResponse(detail.Recipe, detail.RelatedRecipes))
}

func (h *Handler) handleDeleteRecipe(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	deleted, err := h.app.DeleteRecipe(r.Context(), profileID, id)
	if err != nil {
		h.logger.Printf("delete recipe %s: %v", id, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if !deleted {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) handleGetRecipeExtraction(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}

	id := chi.URLParam(r, "id")
	if id == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	extraction, err := h.app.GetRecipeExtraction(r.Context(), profileID, id)
	if err != nil {
		if core.IsNotFound(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.logger.Printf("get extraction %s: %v", id, err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, newRecipeExtractionResponse(extraction))
}

func (h *Handler) handleListProfiles(w http.ResponseWriter, r *http.Request) {
	profiles, err := h.app.ListProfiles(r.Context())
	if err != nil {
		h.logger.Printf("list profiles: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	resp := make([]profileResponse, len(profiles))
	for i, profile := range profiles {
		resp[i] = newProfileResponse(profile)
	}

	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) handleCreateProfile(w http.ResponseWriter, r *http.Request) {
	var req createProfileRequest
	if err := decodeJSON(r, &req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Profile name is required."})
		return
	}

	profile, err := h.app.CreateProfile(r.Context(), name)
	if err != nil {
		h.logger.Printf("create profile: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusCreated, newProfileResponse(profile))
}

func profileIDFromRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	profileID := strings.TrimSpace(r.Header.Get("X-Profile-Id"))
	if profileID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "X-Profile-Id header is required."})
		return "", false
	}
	return profileID, true
}
