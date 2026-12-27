package core

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"slices"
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

type GroceryEdit struct {
	Revision int
	Action   string
	ID       string
	Value    string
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
	buildGroceries(&plan)
	corrections := make(map[string]string)
	for _, item := range plan.Groceries {
		for _, source := range item.Sources {
			if corrected, ok := plan.Corrections[source.ID]; ok {
				corrections[source.ID] = corrected
			}
		}
	}
	plan.Corrections = corrections
	return a.saveWeeklyPlan(ctx, profileID, plan)
}

func (a *App) EditGroceries(ctx context.Context, profileID, weekStart string, edit GroceryEdit) (store.WeeklyPlan, error) {
	plan, err := a.GetWeeklyPlan(ctx, profileID, weekStart)
	if err != nil {
		return store.WeeklyPlan{}, err
	}
	if plan.Revision != edit.Revision {
		return store.WeeklyPlan{}, ErrWeeklyPlanConflict
	}
	value := strings.TrimSpace(edit.Value)
	if len(value) > 500 {
		return store.WeeklyPlan{}, invalidPlan("Use 500 characters or fewer.")
	}

	switch edit.Action {
	case "add":
		if value == "" || len(plan.Groceries) >= 2000 {
			return store.WeeklyPlan{}, invalidPlan("Enter a grocery item or remove an existing item to make room.")
		}
		plan.Groceries = append(plan.Groceries, store.GroceryItem{
			ID: rand.Text(), Name: value, Aisle: "Other", Manual: true, Status: shoppingNeeded,
		})
	case "status", "remove", "pantry_amount", "purchase_amount", "clear_purchases":
		if err := editGroceryItem(&plan, edit, value); err != nil {
			return store.WeeklyPlan{}, err
		}
	case "correct":
		if err := correctGrocerySource(&plan, edit.ID, value); err != nil {
			return store.WeeklyPlan{}, err
		}
	case "choose":
		if err := chooseGrocerySource(&plan, edit.ID, value); err != nil {
			return store.WeeklyPlan{}, err
		}
	case "refresh":
		buildGroceries(&plan)
	case "organize":
		if err := a.organizeGroceries(ctx, &plan); err != nil {
			return store.WeeklyPlan{}, err
		}
	case "confirm_suggestion":
		return a.confirmGrocerySuggestion(ctx, profileID, plan, edit.ID, value)
	default:
		return store.WeeklyPlan{}, invalidPlan("Unknown grocery action.")
	}
	return a.saveWeeklyPlan(ctx, profileID, plan)
}

func editGroceryItem(plan *store.WeeklyPlan, edit GroceryEdit, value string) error {
	for index := range plan.Groceries {
		item := &plan.Groceries[index]
		if item.ID != edit.ID {
			continue
		}
		switch edit.Action {
		case "remove":
			if !item.Manual {
				return invalidPlan("Only manually added items can be removed here.")
			}
			plan.Groceries = append(plan.Groceries[:index], plan.Groceries[index+1:]...)
			return nil
		case "pantry_amount":
			return setPantryAmount(item, value)
		case "purchase_amount":
			return recordGroceryPurchase(item, value)
		case "clear_purchases":
			if !hasGroceryQuantity(*item) {
				return invalidPlan("This item has no recorded purchase quantity.")
			}
			item.Purchased = 0
			if item.Status != "pantry" {
				setGroceryStatus(item, measuredGroceryStatus(item))
			}
			return nil
		}

		if item.Kind == groceryChoice {
			return invalidPlan("Choose an ingredient before checking it off.")
		}
		switch value {
		case "pantry":
			item.Purchased = GroceryPurchased(*item)
			item.OnHand = 0
		case shoppingNeeded:
			switch item.Status {
			case "pantry":
				item.OnHand = 0
			case "purchased":
				item.Purchased = 0
			}
			if hasGroceryQuantity(*item) {
				value = measuredGroceryStatus(item)
			}
		case "purchased":
			if hasGroceryQuantity(*item) {
				_, remaining := GroceryRemaining(*item)
				item.Purchased = GroceryPurchased(*item) + remaining
			}
		default:
			return invalidPlan("Unknown grocery status.")
		}
		setGroceryStatus(item, value)
		return nil
	}
	return invalidPlan("Grocery item was not found.")
}

func correctGrocerySource(plan *store.WeeklyPlan, id, value string) error {
	for _, item := range plan.Groceries {
		for _, source := range item.Sources {
			if source.ID != id {
				continue
			}
			if value == "" {
				value = source.Original
			}
			if value != source.Display {
				delete(plan.Choices, id)
			}
			delete(plan.IngredientRefinements, id)
			if value == source.Original {
				delete(plan.Corrections, id)
			} else {
				if plan.Corrections == nil {
					plan.Corrections = make(map[string]string)
				}
				plan.Corrections[id] = value
			}
			buildGroceries(plan)
			return nil
		}
	}
	return invalidPlan("Ingredient line was not found.")
}

func chooseGrocerySource(plan *store.WeeklyPlan, id, value string) error {
	for _, item := range plan.Groceries {
		for _, source := range item.Sources {
			if source.ID != id {
				continue
			}
			if len(source.Options) == 0 || (value != "" && !slices.Contains(source.Options, value)) {
				return invalidPlan("Select one of the recipe's ingredient options.")
			}
			if value == "" {
				delete(plan.Choices, id)
			} else {
				if plan.Choices == nil {
					plan.Choices = make(map[string]string)
				}
				plan.Choices[id] = value
			}
			buildGroceries(plan)
			return nil
		}
	}
	return invalidPlan("Ingredient line was not found.")
}

func (a *App) saveWeeklyPlan(ctx context.Context, profileID string, plan store.WeeklyPlan) (store.WeeklyPlan, error) {
	if err := a.store.SaveWeeklyPlan(ctx, profileID, &plan); err != nil {
		return store.WeeklyPlan{}, err
	}
	return plan, nil
}
