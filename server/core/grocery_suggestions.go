package core

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jsness/recipe-extractor/server/extractor"
	"github.com/jsness/recipe-extractor/server/store"
)

var (
	ErrGrocerySuggestionsUnavailable = errors.New("Anthropic grocery suggestions are not configured")
	ErrNoGrocerySuggestion           = errors.New("no usable suggestion for this ingredient")
	ErrGrocerySuggestionProvider     = errors.New("Anthropic grocery suggestion failed")
)

type GrocerySuggestion struct {
	Correction string
	Saved      bool
}

func (a *App) GrocerySuggestionsAvailable() bool {
	return a.groceryModel != nil
}

func (a *App) SuggestGrocery(ctx context.Context, profileID, weekStart string, revision int, id string) (GrocerySuggestion, error) {
	plan, err := a.GetWeeklyPlan(ctx, profileID, weekStart)
	if err != nil {
		return GrocerySuggestion{}, err
	}
	if plan.Revision != revision {
		return GrocerySuggestion{}, ErrWeeklyPlanConflict
	}
	source, recipeID, err := reviewGrocerySource(plan, id)
	if err != nil {
		return GrocerySuggestion{}, err
	}

	cached, err := a.store.GetGroceryInterpretation(ctx, profileID, recipeID, source.Display)
	if err != nil && !IsNotFound(err) {
		return GrocerySuggestion{}, err
	}
	if groceryCorrectionIsUsable(cached) {
		return GrocerySuggestion{Correction: cached, Saved: true}, nil
	}
	if !a.GrocerySuggestionsAvailable() {
		return GrocerySuggestion{}, ErrGrocerySuggestionsUnavailable
	}

	suggestion, err := a.groceryModel.SuggestIngredient(ctx, source.Display)
	if err != nil {
		return GrocerySuggestion{}, fmt.Errorf("%w: %v", ErrGrocerySuggestionProvider, err)
	}
	correction := formatGrocerySuggestion(suggestion)
	if !groceryCorrectionIsUsable(correction) {
		return GrocerySuggestion{}, ErrNoGrocerySuggestion
	}
	return GrocerySuggestion{Correction: correction}, nil
}

func reviewGrocerySource(plan store.WeeklyPlan, id string) (store.GrocerySource, string, error) {
	for _, item := range plan.Groceries {
		if !item.Review {
			continue
		}
		for _, source := range item.Sources {
			if source.ID != id {
				continue
			}
			if len(source.Display) == 0 || len(source.Display) > 500 {
				return store.GrocerySource{}, "", invalidPlan("This ingredient line is too long to suggest a correction.")
			}
			mealID, _, _ := strings.Cut(source.ID, ":")
			for _, meal := range plan.Meals {
				if meal.ID == mealID {
					return source, meal.RecipeID, nil
				}
			}
		}
	}
	return store.GrocerySource{}, "", invalidPlan("Select an ingredient source that still needs review.")
}

func groceryCorrectionIsUsable(correction string) bool {
	if correction == "" || len(correction) > 500 || strings.ContainsAny(correction, "\r\n\x00") {
		return false
	}
	item, _, _ := interpretGrocery(correction, "")
	return !item.Review && item.Kind != groceryChoice
}

func formatGrocerySuggestion(suggestion *extractor.IngredientSuggestion) string {
	if suggestion == nil {
		return ""
	}
	ingredient := strings.TrimSpace(suggestion.Ingredient)
	amount := normalizeGroceryLine(suggestion.Amount)
	unit := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(suggestion.Unit), "."))
	if ingredient == "" || strings.ContainsAny(ingredient, "\r\n\x00") || (amount == "" && unit != "") {
		return ""
	}
	var upper string
	if amount != "" {
		match := rangePattern.FindStringSubmatch(amount)
		if match == nil {
			match = amountPattern.FindStringSubmatch(amount)
		}
		if match == nil || match[0] != amount {
			return ""
		}
		upper = match[len(match)-1]
	}

	if suggestion.PackageSize != "" {
		size := normalizePackageSize(normalizeGroceryLine(suggestion.PackageSize))
		if size == "" {
			return ""
		}
		unit = strings.TrimSuffix(unit, "s")
		switch unit {
		case "can", "jar", "package", "bag", "bottle", "packet":
			if count, _ := numericAmount(upper); count > 1 {
				unit += "s"
			}
			unit = fmt.Sprintf("%s (%s each)", unit, size)
		default:
			return ""
		}
	} else {
		switch unit {
		case "", "fl oz", "fluid ounce", "fluid ounces", "package", "packages":
		default:
			if _, known := groceryUnits[unit]; !known {
				return ""
			}
		}
	}

	line := ingredient
	if unit != "" {
		line = unit + " " + line
	}
	if amount != "" {
		line = amount + " " + line
	}
	if suggestion.ToTaste {
		line += " (to taste)"
	}
	if suggestion.Optional {
		line += " (optional)"
	}
	return line
}

func (a *App) confirmGrocerySuggestion(ctx context.Context, profileID string, plan store.WeeklyPlan, id, correction string) (store.WeeklyPlan, error) {
	source, recipeID, err := reviewGrocerySource(plan, id)
	if err != nil {
		return store.WeeklyPlan{}, err
	}
	if !groceryCorrectionIsUsable(correction) {
		return store.WeeklyPlan{}, invalidPlan("Enter a recognizable ingredient and quantity before confirming.")
	}
	if err := correctGrocerySource(&plan, id, correction); err != nil {
		return store.WeeklyPlan{}, err
	}
	interpretation := store.GroceryInterpretation{
		RecipeID: recipeID, SourceLine: source.Display, Correction: correction,
	}
	if err := a.store.SaveGroceryInterpretation(ctx, profileID, &plan, interpretation); err != nil {
		return store.WeeklyPlan{}, err
	}
	return plan, nil
}
