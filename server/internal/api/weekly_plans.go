package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

type weeklyMenuRequest struct {
	Revision        int                    `json:"revision"`
	DefaultServings int                    `json:"default_servings"`
	Meals           []core.WeeklyMealInput `json:"meals"`
}

type groceryEditRequest struct {
	Revision int    `json:"revision"`
	Action   string `json:"action"`
	ID       string `json:"id"`
	Value    string `json:"value"`
}

type weeklyMealResponse struct {
	ID           string  `json:"id"`
	RecipeID     string  `json:"recipe_id"`
	Title        string  `json:"title"`
	Yield        *string `json:"yield"`
	Servings     int     `json:"servings"`
	BaseServings int     `json:"base_servings"`
	Original     int     `json:"original_servings"`
	Day          *int    `json:"day"`
}

type grocerySourceResponse struct {
	ID       string   `json:"id"`
	Recipe   string   `json:"recipe"`
	Group    string   `json:"group"`
	Original string   `json:"original"`
	Display  string   `json:"display"`
	Options  []string `json:"options,omitempty"`
	Choice   string   `json:"choice,omitempty"`
	ToTaste  bool     `json:"to_taste,omitempty"`
	Min      float64  `json:"min"`
	Max      float64  `json:"max"`
}

type groceryItemResponse struct {
	ID           string                  `json:"id"`
	Name         string                  `json:"name"`
	Aisle        string                  `json:"aisle"`
	Group        string                  `json:"group,omitempty"`
	Kind         string                  `json:"kind,omitempty"`
	Unit         string                  `json:"unit"`
	PackageSize  string                  `json:"package_size,omitempty"`
	Min          float64                 `json:"min"`
	Max          float64                 `json:"max"`
	OnHand       float64                 `json:"on_hand"`
	Purchased    float64                 `json:"purchased_amount"`
	RemainingMin float64                 `json:"remaining_min"`
	RemainingMax float64                 `json:"remaining_max"`
	Review       bool                    `json:"review"`
	Manual       bool                    `json:"manual"`
	Status       string                  `json:"status"`
	Recheck      bool                    `json:"recheck"`
	PreviousMin  float64                 `json:"previous_min"`
	PreviousMax  float64                 `json:"previous_max"`
	Sources      []grocerySourceResponse `json:"sources"`
}

type weeklyPlanResponse struct {
	GrocerySuggestionsAvailable bool                  `json:"grocery_suggestions_available"`
	WeekStart                   string                `json:"week_start"`
	Revision                    int                   `json:"revision"`
	DefaultServings             int                   `json:"default_servings"`
	Meals                       []weeklyMealResponse  `json:"meals"`
	Groceries                   []groceryItemResponse `json:"groceries"`
}

func newWeeklyPlanResponse(plan store.WeeklyPlan) weeklyPlanResponse {
	response := weeklyPlanResponse{
		WeekStart: plan.WeekStart, Revision: plan.Revision, DefaultServings: plan.DefaultServings,
		Meals:     make([]weeklyMealResponse, 0, len(plan.Meals)),
		Groceries: make([]groceryItemResponse, 0, len(plan.Groceries)),
	}
	for _, meal := range plan.Meals {
		response.Meals = append(response.Meals, weeklyMealResponse{
			ID: meal.ID, RecipeID: meal.RecipeID, Title: meal.Title, Yield: meal.Yield,
			Servings: meal.Servings, BaseServings: meal.BaseServings,
			Original: core.DetectedServings(meal.Yield), Day: meal.Day,
		})
	}
	for _, item := range plan.Groceries {
		min, max := core.GroceryRemaining(item)
		grocery := groceryItemResponse{
			ID: item.ID, Name: item.Name, Aisle: item.Aisle, Group: item.Group, Kind: item.Kind,
			Unit: item.Unit, PackageSize: item.PackageSize, Min: item.Min, Max: item.Max,
			OnHand: item.OnHand, Purchased: core.GroceryPurchased(item), RemainingMin: min, RemainingMax: max,
			Review: item.Review, Manual: item.Manual, Status: item.Status, Recheck: item.Recheck,
			PreviousMin: item.PreviousMin, PreviousMax: item.PreviousMax,
			Sources: make([]grocerySourceResponse, 0, len(item.Sources)),
		}
		for _, source := range item.Sources {
			grocery.Sources = append(grocery.Sources, grocerySourceResponse{
				ID: source.ID, Recipe: source.Recipe, Group: source.Group,
				Original: source.Original, Display: source.Display,
				Min: source.Min, Max: source.Max, Options: source.Options, Choice: source.Choice, ToTaste: source.ToTaste,
			})
		}
		response.Groceries = append(response.Groceries, grocery)
	}
	return response
}

func (h *Handler) handleWeeklyPlan(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}
	weekStart := chi.URLParam(r, "week")
	var plan store.WeeklyPlan
	var err error
	switch r.Method {
	case http.MethodGet:
		plan, err = h.app.GetWeeklyPlan(r.Context(), profileID, weekStart)
	case http.MethodPut:
		var body weeklyMenuRequest
		if !decodeWeeklyPlanRequest(w, r, &body) {
			return
		}
		menu := core.WeeklyMenu{Revision: body.Revision, DefaultServings: body.DefaultServings, Meals: body.Meals}
		plan, err = h.app.SaveWeeklyMenu(r.Context(), profileID, weekStart, menu)
	case http.MethodPatch:
		var body groceryEditRequest
		if !decodeWeeklyPlanRequest(w, r, &body) {
			return
		}
		plan, err = h.app.EditGroceries(r.Context(), profileID, weekStart, core.GroceryEdit(body))
	}
	switch {
	case err == nil:
		resp := newWeeklyPlanResponse(plan)
		resp.GrocerySuggestionsAvailable = h.app.GrocerySuggestionsAvailable()
		writeJSON(w, http.StatusOK, resp)
	case errors.Is(err, core.ErrInvalidWeeklyPlan):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, core.ErrWeeklyPlanConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This week changed in another tab. Reload the week before saving again."})
	case errors.Is(err, core.ErrGrocerySuggestionsUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Anthropic grocery suggestions are unavailable."})
	case errors.Is(err, core.ErrGrocerySuggestionProvider):
		h.logger.Printf("organize groceries: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Anthropic couldn’t organize this list. Try again."})
	case core.IsNotFound(err):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Profile or recipe was not found."})
	default:
		h.logger.Printf("weekly plan: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load or save this week."})
	}
}

func (h *Handler) handleGrocerySuggestion(w http.ResponseWriter, r *http.Request) {
	profileID, ok := profileIDFromRequest(w, r)
	if !ok {
		return
	}
	var body struct {
		Revision int    `json:"revision"`
		ID       string `json:"id"`
	}
	if !decodeWeeklyPlanRequest(w, r, &body) {
		return
	}
	suggestion, err := h.app.SuggestGrocery(r.Context(), profileID, chi.URLParam(r, "week"), body.Revision, body.ID)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, struct {
			Correction string `json:"correction"`
			Saved      bool   `json:"saved"`
		}{Correction: suggestion.Correction, Saved: suggestion.Saved})
	case errors.Is(err, core.ErrNoGrocerySuggestion):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": "Anthropic couldn’t suggest a usable correction. You can edit the line manually."})
	case errors.Is(err, core.ErrGrocerySuggestionsUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "Anthropic grocery suggestions are unavailable."})
	case errors.Is(err, core.ErrWeeklyPlanConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This week changed in another tab. Reload the week before requesting a suggestion."})
	case errors.Is(err, core.ErrInvalidWeeklyPlan):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case core.IsNotFound(err):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Profile was not found."})
	case errors.Is(err, core.ErrGrocerySuggestionProvider):
		h.logger.Printf("grocery suggestion: %v", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not get a grocery suggestion from Anthropic. You can edit the line manually."})
	default:
		h.logger.Printf("grocery suggestion: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not read this grocery list. Try reloading the week."})
	}
}

func decodeWeeklyPlanRequest(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	var extra any
	if err := decoder.Decode(dst); err != nil || decoder.Decode(&extra) != io.EOF {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid weekly plan request."})
		return false
	}
	return true
}
