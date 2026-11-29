package api

import (
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

type sharedRecipeResponse struct {
	Title        string                  `json:"title"`
	Ingredients  []store.IngredientGroup `json:"ingredients"`
	Instructions []string                `json:"instructions"`
	Yield        *string                 `json:"yield,omitempty"`
	Times        map[string]string       `json:"times,omitempty"`
	Notes        *string                 `json:"notes,omitempty"`
	Reminder     *string                 `json:"reminder,omitempty"`
	SourceURL    string                  `json:"source_url"`
}

type recipeShareResponse struct {
	URL *string `json:"url"`
}

func parsePublicBaseURL(raw string, logger *log.Logger) url.URL {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return url.URL{}
	}
	base, err := url.Parse(raw)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") ||
		base.Hostname() == "" || base.User != nil || (base.Path != "" && base.Path != "/") ||
		base.ForceQuery || base.RawQuery != "" || base.Fragment != "" {
		logger.Print("PUBLIC_BASE_URL must be an HTTP or HTTPS origin; using the browser origin for share links")
		return url.URL{}
	}
	return url.URL{Scheme: base.Scheme, Host: base.Host}
}

func sharedRecipeHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
}

func sharedRecipePageHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/recipe" || strings.HasPrefix(r.URL.Path, "/recipe/") {
			sharedRecipeHeaders(w)
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handler) handleGetSharedRecipe(w http.ResponseWriter, r *http.Request) {
	sharedRecipeHeaders(w)
	shareID := chi.URLParam(r, "shareID")
	if !validUUID(shareID) {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	recipe, err := h.app.GetSharedRecipe(r.Context(), shareID)
	if err != nil {
		if core.IsNotFound(err) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.logger.Printf("get shared recipe: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	sourceURL := ""
	if source, err := url.Parse(recipe.SourceURL); err == nil &&
		(source.Scheme == "http" || source.Scheme == "https") && source.Hostname() != "" && source.User == nil {
		sourceURL = recipe.SourceURL
	}
	writeJSON(w, http.StatusOK, sharedRecipeResponse{
		Title: recipe.Title, Ingredients: recipe.Ingredients, Instructions: recipe.Instructions,
		Yield: recipe.Yield, Times: recipe.Times, Notes: recipe.Notes,
		Reminder: recipe.Reminder, SourceURL: sourceURL,
	})
}

func (h *Handler) handleRecipeShare(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}
	id := chi.URLParam(r, "id")
	if !validUUID(id) || !validUUID(profileID) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Recipe and profile IDs must be valid UUIDs."})
		return
	}

	var shareID *string
	var err error
	if r.Method == http.MethodGet {
		shareID, err = h.app.GetRecipeShare(r.Context(), profileID, id)
	} else {
		shareID, err = h.app.SetRecipeShare(r.Context(), profileID, id,
			r.Method != http.MethodDelete, r.Method == http.MethodPost)
	}
	if err != nil {
		if core.IsNotFound(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Recipe not found."})
			return
		}
		h.logger.Printf("manage recipe share %s: %v", id, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Unable to manage the recipe link."})
		return
	}
	resp := recipeShareResponse{}
	if shareID != nil {
		base := h.publicBaseURL
		base.Path = "/recipe/" + *shareID
		link := base.String()
		resp.URL = &link
	}
	writeJSON(w, http.StatusOK, resp)
}
