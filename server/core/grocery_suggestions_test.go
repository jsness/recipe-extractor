package core

import (
	"testing"

	"github.com/jsness/recipe-extractor/server/extractor"
	"github.com/jsness/recipe-extractor/server/store"
)

func TestFormatGrocerySuggestion(t *testing.T) {
	tests := []struct {
		name  string
		input *extractor.IngredientSuggestion
		want  string
	}{
		{"labeled package", &extractor.IngredientSuggestion{
			Ingredient: "fire-roasted diced tomatoes", Amount: "2", Unit: "cans", PackageSize: "14 ounces",
		}, "2 cans (14 oz each) fire-roasted diced tomatoes"},
		{"original range", &extractor.IngredientSuggestion{
			Ingredient: "olive oil", Amount: "1-2", Unit: "tbsp", Optional: true,
		}, "1-2 tbsp olive oil (optional)"},
		{"to taste", &extractor.IngredientSuggestion{
			Ingredient: "black pepper", ToTaste: true,
		}, "black pepper (to taste)"},
		{"invalid amount", &extractor.IngredientSuggestion{
			Ingredient: "salt", Amount: "a ton", Unit: "tsp",
		}, ""},
		{"invalid package size", &extractor.IngredientSuggestion{
			Ingredient: "beans", Amount: "2", Unit: "cans", PackageSize: "medium",
		}, ""},
		{"unknown unit", &extractor.IngredientSuggestion{
			Ingredient: "cream", Amount: "2", Unit: "something",
		}, ""},
		{"no interpretation", nil, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			correction := formatGrocerySuggestion(tc.input)
			if correction != tc.want {
				t.Fatalf("suggestion produced %q, want %q", correction, tc.want)
			}
			if groceryCorrectionIsUsable(correction) != (tc.want != "") {
				t.Fatalf("unexpected usability of %q", correction)
			}
		})
	}
}

func TestConfirmedGroceryPackageSizesStayDistinct(t *testing.T) {
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{{
		ID: "meal", Ingredients: []store.IngredientGroup{{Items: []string{
			"2 cans (14 oz each) fire-roasted diced tomatoes",
			"1 can (14 ounce each) fire-roasted diced tomatoes",
			"1 can (28 oz each) fire-roasted diced tomatoes",
			"28 oz fire-roasted diced tomatoes",
		}}},
	}}}
	buildGroceries(&plan)
	if len(plan.Groceries) != 3 {
		t.Fatalf("package sizes and loose weights must stay distinct: %+v", plan.Groceries)
	}
	if item := plan.Groceries[0]; item.Min != 3 || item.PackageSize != "14 oz" || len(item.Sources) != 2 {
		t.Fatalf("identical packages should combine: %+v", item)
	}
}
