package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jsness/recipe-extractor/server/store"
)

var (
	ErrInvalidWeeklyPlan  = errors.New("invalid weekly plan")
	ErrWeeklyPlanConflict = store.ErrWeeklyPlanConflict
	weeklyPlanUUID        = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type WeeklyMenu struct {
	Revision        int
	DefaultServings int
	Meals           []WeeklyMealInput
}

type WeeklyMealInput struct {
	ID           string `json:"id"`
	RecipeID     string `json:"recipe_id"`
	Servings     int    `json:"servings"`
	BaseServings int    `json:"base_servings"`
	Day          *int   `json:"day"`
}

var servingPattern = regexp.MustCompile(`(?i)^(?:serves\s+)?([0-9]+)(?:\s+(?:servings?|people|persons?))?$`)

// DetectedServings reads a single serving count from a recipe yield.
func DetectedServings(yield *string) int {
	if yield == nil {
		return 0
	}
	match := servingPattern.FindStringSubmatch(strings.TrimSpace(*yield))
	if match == nil {
		return 0
	}
	count, _ := strconv.Atoi(match[1])
	if count > 10000 {
		return 0
	}
	return count
}

func invalidPlan(message string) error {
	return fmt.Errorf("%w: %s", ErrInvalidWeeklyPlan, message)
}

func (a *App) GetWeeklyPlan(ctx context.Context, profileID, weekStart string) (store.WeeklyPlan, error) {
	date, err := time.Parse(time.DateOnly, weekStart)
	if err != nil || date.Year() < 1 || date.Weekday() != time.Monday {
		return store.WeeklyPlan{}, invalidPlan("Choose a Monday as the start of the week.")
	}
	if !weeklyPlanUUID.MatchString(profileID) {
		return store.WeeklyPlan{}, invalidPlan("Invalid profile ID.")
	}
	return a.store.GetWeeklyPlan(ctx, profileID, weekStart)
}

func (a *App) SaveWeeklyMenu(ctx context.Context, profileID, weekStart string, menu WeeklyMenu) (store.WeeklyPlan, error) {
	if menu.DefaultServings < 0 || menu.DefaultServings > 100 || len(menu.Meals) > 35 || menu.Revision < 0 {
		return store.WeeklyPlan{}, invalidPlan("Choose up to 35 meals and leave weekly servings blank or enter 1–100.")
	}
	plan, err := a.GetWeeklyPlan(ctx, profileID, weekStart)
	if err != nil {
		return store.WeeklyPlan{}, err
	}
	if plan.Revision != menu.Revision {
		return store.WeeklyPlan{}, ErrWeeklyPlanConflict
	}

	existing := make(map[string]store.PlannedMeal, len(plan.Meals))
	for _, meal := range plan.Meals {
		existing[meal.ID] = meal
	}
	meals := make([]store.PlannedMeal, 0, len(menu.Meals))
	for _, input := range menu.Meals {
		if input.Servings < 0 || input.Servings > 100 || input.BaseServings < 0 || input.BaseServings > 10000 ||
			(input.Day != nil && (*input.Day < 0 || *input.Day > 6)) {
			return store.WeeklyPlan{}, invalidPlan("Check the servings, original yield, and day for each meal.")
		}
		var meal store.PlannedMeal
		if input.ID == "" {
			if !weeklyPlanUUID.MatchString(input.RecipeID) {
				return store.WeeklyPlan{}, invalidPlan("Invalid recipe ID.")
			}
			recipe, err := a.store.GetRecipeByID(ctx, profileID, input.RecipeID)
			if err != nil {
				return store.WeeklyPlan{}, err
			}
			meal = store.PlannedMeal{
				ID: rand.Text(), RecipeID: recipe.ID, Title: recipe.Title,
				Ingredients: recipe.Ingredients, Yield: recipe.Yield,
			}
		} else {
			var found bool
			meal, found = existing[input.ID]
			if !found || (input.RecipeID != "" && !strings.EqualFold(input.RecipeID, meal.RecipeID)) {
				return store.WeeklyPlan{}, invalidPlan("Invalid or duplicate planned meal.")
			}
			delete(existing, input.ID)
		}
		meal.Servings = input.Servings
		meal.BaseServings = input.BaseServings
		meal.Day = input.Day
		meals = append(meals, meal)
	}

	plan.DefaultServings = menu.DefaultServings
	plan.Meals = meals
	if err := a.store.SaveWeeklyPlan(ctx, profileID, &plan); err != nil {
		return store.WeeklyPlan{}, err
	}
	return plan, nil
}
