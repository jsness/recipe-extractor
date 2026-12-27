package core

import (
	"testing"

	"github.com/jsness/recipe-extractor/server/extractor"
	"github.com/jsness/recipe-extractor/server/store"
)

func TestGroceryOrganizationRefinesWholeList(t *testing.T) {
	yield := "4 servings"
	plan := store.WeeklyPlan{
		WeekStart: "2026-12-14",
		Meals: []store.PlannedMeal{{
			ID: "meal", Yield: &yield, Servings: 8,
			Ingredients: []store.IngredientGroup{{Items: []string{
				"1 cup chickpeas", "1 cup garbanzo beans",
				"2 (15-ounce) cans tomato sauce", "Monterrey Jack Cheese",
				"3 cups water, (or beef broth)", "1 egg", "1 cup salt",
			}}},
		}},
		Corrections: map[string]string{"meal:0:6": "1 tsp salt"},
	}
	buildGroceries(&plan)
	for i := range plan.Groceries {
		if plan.Groceries[i].Name == "egg" {
			plan.Groceries[i].OnHand = 1
			plan.Groceries[i].Purchased = 1
			plan.Groceries[i].Status = "purchased"
		}
	}
	edits := map[string]extractor.GroceryListEdit{
		"1 cup garbanzo beans":           {Name: "chickpeas", Aisle: "Pantry"},
		"1 cup chickpeas":                {Aisle: "Pantry"},
		"2 (15-ounce) cans tomato sauce": {Line: "2 cans (15 oz each) tomato sauce", Aisle: "Pantry"},
		"Monterrey Jack Cheese":          {Name: "Monterey Jack cheese", Aisle: "Dairy & eggs"},
		"3 cups water, (or beef broth)":  {Line: "3 cups water or beef broth", Name: "water", Aisle: "Pantry"},
	}
	input, sources, _ := groceryOrganizationInput(plan)
	if len(input) != len(edits) {
		t.Fatalf("model should receive all eligible sources and skip protected edits: %+v", input)
	}
	plan.IngredientRefinements = make(map[string]store.IngredientRefinement)
	for i, line := range input {
		plan.IngredientRefinements[sources[i]] = validatedGroceryRefinement(line, edits[line.Line])
	}
	buildGroceries(&plan)
	found := make(map[string]store.GroceryItem)
	for _, item := range plan.Groceries {
		found[item.Name] = item
		if item.Review {
			t.Errorf("unexpected unresolved item: %+v", item)
		}
	}
	if item := found["chickpeas"]; item.Min != 4 || item.Unit != "cup" || item.Aisle != "Pantry" || len(item.Sources) != 2 {
		t.Errorf("chickpeas should combine using the planned serving scale: %+v", item)
	}
	if item := found["tomato sauce"]; item.Min != 4 || item.PackageSize != "15 oz" || item.Sources[0].Original != "2 (15-ounce) cans tomato sauce" {
		t.Errorf("package interpretation should preserve size and original: %+v", item)
	}
	if item := found["monterey jack cheese"]; item.Kind != groceryUnmeasured || item.Aisle != "Dairy & eggs" {
		t.Errorf("unspecified cheese should be listed without a guessed quantity: %+v", item)
	}
	if item := found["water or beef broth"]; item.Kind != groceryChoice || item.Min != 6 {
		t.Errorf("an alternative should require a choice: %+v", item)
	}
	if item := found["egg"]; item.OnHand != 1 || item.Purchased != 1 || item.Status != "purchased" {
		t.Errorf("tracked stock and purchase should survive: %+v", item)
	}
	if item := found["salt"]; item.Min != 2 || item.Unit != "tsp" {
		t.Errorf("manual correction should survive: %+v", item)
	}
}

func TestGroceryOrganizationRejectsChangedMeasurements(t *testing.T) {
	for _, tc := range []struct{ source, rewrite string }{
		{"2 (15-ounce) cans tomato sauce", "1 can (15 oz each) tomato sauce"},
		{"2 (15-ounce) cans tomato sauce", "2 cans (24 oz each) tomato sauce"},
		{"3 cups broth (to taste)", "3 tbsp broth"},
		{"1 kg beef chuck (trimmed)", "1 g beef chuck"},
		{"salt", "2 tsp salt"},
	} {
		refinement := validatedGroceryRefinement(
			extractor.GroceryListInput{Line: tc.source},
			extractor.GroceryListEdit{Line: tc.rewrite},
		)
		if refinement.Line != "" {
			t.Errorf("accepted changed amount for %q: %+v", tc.source, refinement)
		}
	}
	refinement := validatedGroceryRefinement(
		extractor.GroceryListInput{Line: "1 cup salted butter", Name: "salted butter", Aisle: "Dairy & eggs"},
		extractor.GroceryListEdit{Name: "unsalted butter", Line: "6 cups salted butter"},
	)
	if refinement != (store.IngredientRefinement{}) {
		t.Fatalf("accepted a substitution or new quantity: %+v", refinement)
	}
}

func TestGroceryOrganizationPreservesGroundBeefRatios(t *testing.T) {
	known := extractor.GroceryListInput{
		Line: "2 pounds ground beef, (80 percent lean/20 percent fat)", Name: "ground beef 80% lean", Aisle: "Meat & seafood",
	}
	for _, label := range []string{"ground beef", "ground beef 90% lean"} {
		if edit := validatedGroceryRefinement(known, extractor.GroceryListEdit{Name: label}); edit.Name != "" {
			t.Errorf("accepted a ratio-changing name: %+v", edit)
		}
		item, _, _ := interpretGrocery(known.Line, "")
		item = refineGrocery(item, store.IngredientRefinement{Name: label}, false)
		if item.Name != known.Name {
			t.Errorf("existing model data changed the original ratio: %+v", item)
		}
	}
	if edit := validatedGroceryRefinement(
		extractor.GroceryListInput{Line: "2 lb ground beef (brown first)"},
		extractor.GroceryListEdit{Line: "2 lb ground beef 80% lean"},
	); edit.Line != "" {
		t.Fatalf("accepted an invented fat ratio: %+v", edit)
	}
}
