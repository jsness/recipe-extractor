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

type weeklyMealResponse struct {
	Ingredients  []store.IngredientGroup `json:"ingredients"`
	ID           string                  `json:"id"`
	RecipeID     string                  `json:"recipe_id"`
	Title        string                  `json:"title"`
	Yield        *string                 `json:"yield"`
	Servings     int                     `json:"servings"`
	BaseServings int                     `json:"base_servings"`
	Original     int                     `json:"original_servings"`
	Day          *int                    `json:"day"`
}

type weeklyPlanResponse struct {
	WeekStart       string               `json:"week_start"`
	Revision        int                  `json:"revision"`
	DefaultServings int                  `json:"default_servings"`
	Meals           []weeklyMealResponse `json:"meals"`
}

func newWeeklyPlanResponse(plan store.WeeklyPlan) weeklyPlanResponse {
	response := weeklyPlanResponse{
		WeekStart: plan.WeekStart, Revision: plan.Revision, DefaultServings: plan.DefaultServings,
		Meals: make([]weeklyMealResponse, 0, len(plan.Meals)),
	}
	for _, meal := range plan.Meals {
		response.Meals = append(response.Meals, weeklyMealResponse{
			Ingredients: meal.Ingredients, ID: meal.ID, RecipeID: meal.RecipeID, Title: meal.Title, Yield: meal.Yield,
			Servings: meal.Servings, BaseServings: meal.BaseServings,
			Original: core.DetectedServings(meal.Yield), Day: meal.Day,
		})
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

	}
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, newWeeklyPlanResponse(plan))
	case errors.Is(err, core.ErrInvalidWeeklyPlan):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, core.ErrWeeklyPlanConflict):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "This week changed in another tab. Reload the week before saving again."})
	case core.IsNotFound(err):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Profile or recipe was not found."})
	default:
		h.logger.Printf("weekly plan: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Could not load or save this week."})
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
