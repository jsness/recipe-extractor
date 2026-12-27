package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"

	"github.com/jsness/recipe-extractor/server/core"
)

type searchResult struct {
	recipeSummaryResponse
	MatchedIngredients []string `json:"matched_ingredients,omitempty"`
	MatchedReminder    bool     `json:"matched_reminder,omitempty"`
}

type searchResponse struct {
	Results []searchResult `json:"results"`
	Total   int            `json:"total"`
}

func (h *Handler) handleSearchRecipes(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	in := core.RecipeSearch{
		Query: params.Get("q"), Include: params["include"], Exclude: params["exclude"],
		Match: params.Get("match"), Sort: params.Get("sort"), Reminder: params.Get("reminder"),
	}
	if params.Has("has_reminder") {
		v := params.Get("has_reminder")
		if v != "true" && v != "false" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		has := v == "true"
		in.HasReminder = &has
	}
	for key, dest := range map[string]*int{"limit": &in.Limit, "offset": &in.Offset} {
		if params.Has(key) {
			*dest, err = strconv.Atoi(params.Get(key))
			if err != nil || (key == "limit" && *dest == 0) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
	}
	page, err := h.app.SearchRecipes(r.Context(), profileID, in)
	if errors.Is(err, core.ErrInvalidSearch) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err != nil {
		h.logger.Printf("search recipes: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	resp := searchResponse{Total: page.Total, Results: make([]searchResult, 0, len(page.Results))}
	for _, hit := range page.Results {
		resp.Results = append(resp.Results, searchResult{
			recipeSummaryResponse: summarizeRecipe(hit.RecipeSummary),
			MatchedIngredients:    hit.MatchedIngredients,
			MatchedReminder:       hit.MatchedReminder,
		})
	}
	writeJSON(w, http.StatusOK, resp)
}
