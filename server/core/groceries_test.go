package core

import (
	"slices"
	"testing"

	"github.com/jsness/recipe-extractor/server/store"
)

func TestParseGrocery(t *testing.T) {
	tests := []struct {
		line, name, unit string
		min, max         float64
	}{
		{"1onion", "onion", "", 1, 1},
		{"1 - onion", "onion", "", 1, 1},
		{"1 Onion, chopped", "onion", "", 1, 1},
		{"1–2 onions", "onion", "", 1, 2},
		{"1½ cups of diced onion", "diced onion", "cup", 1.5, 1.5},
		{"1 1/2 cups tomatoes", "tomato", "cup", 1.5, 1.5},
		{"0.5 kg tomatoes", "tomato", "g", 500, 500},
		{"4 fl oz milk", "milk", "fl oz", 4, 4},
		{"2 garlic cloves", "garlic", "clove", 2, 2},
		{"1 clove garlic, minced", "garlic", "clove", 1, 1},
		{"2 red onions", "red onion", "", 2, 2},
	}
	for _, tc := range tests {
		t.Run(tc.line, func(t *testing.T) {
			item, ok := parseGrocery(tc.line)
			if !ok || item.Name != tc.name || item.Unit != tc.unit || item.Min != tc.min || item.Max != tc.max {
				t.Fatalf("parseGrocery(%q) = %+v, %t", tc.line, item, ok)
			}
		})
	}
	for _, line := range []string{
		"salt to taste", "2 (14-oz) cans tomatoes", "1 cup cream or milk",
		"1/0 onion", "2–1 onions", "1 T salt", "1 t salt",
	} {
		if item, ok := parseGrocery(line); ok {
			t.Errorf("%q should require review, got %+v", line, item)
		}
	}
}

func TestBuildGroceries(t *testing.T) {
	servesFour, cookies := "Serves 4", "makes 24 cookies"
	plan := store.WeeklyPlan{
		DefaultServings: 4,
		Meals: []store.PlannedMeal{
			{ID: "a", Yield: &servesFour, Ingredients: []store.IngredientGroup{{Items: []string{
				"1onion", "200 g tomatoes", "1 cup diced onion", "salt to taste",
			}}}},
			{ID: "b", Yield: &servesFour, Ingredients: []store.IngredientGroup{{Items: []string{
				"1 - onion", "0.5 kg tomatoes", "½ cup heavy cream",
			}}}},
			{ID: "c", Yield: &cookies, Ingredients: []store.IngredientGroup{{Items: []string{"1 onion", "1 egg"}}}},
		},
		Groceries: []store.GroceryItem{{ID: "manual", Manual: true, Name: "Bread", Status: "purchased"}},
	}

	buildGroceries(&plan)
	find := func(id string) *store.GroceryItem {
		t.Helper()
		for i := range plan.Groceries {
			if plan.Groceries[i].ID == id {
				return &plan.Groceries[i]
			}
		}
		t.Fatalf("missing grocery %q, got %+v", id, plan.Groceries)
		return nil
	}
	onion := groceryKey("onion", "")
	if item := find(onion); item.Min != 3 || len(item.Sources) != 3 {
		t.Fatalf("combined onions = %+v", item)
	}
	if item := find(groceryKey("tomato", "g")); item.Min != 700 {
		t.Fatalf("combined tomato weight = %+v", item)
	}
	if item := find(groceryKey("diced onion", "cup")); item.Min != 1 {
		t.Fatalf("diced onion quantity = %+v", item)
	}
	if item := find("a:0:3"); item.Kind != groceryPantryPrompt || len(item.Sources) != 1 {
		t.Fatalf("salt should be a pantry prompt: %+v", item)
	}

	find(onion).Status = "pantry"
	find(groceryKey("egg", "")).Status = "purchased"
	plan.DefaultServings = 6
	buildGroceries(&plan)
	if item := find(onion); item.Min != 4 || item.Status != shoppingNeeded || !item.Recheck || item.PreviousMin != 3 {
		t.Fatalf("increased onion requirement should reopen pantry item: %+v", item)
	}
	if item := find(groceryKey("egg", "")); item.Status != "purchased" || item.Min != 1 {
		t.Fatalf("batch yield should stay as written: %+v", item)
	}
	if item := find("manual"); item.Status != "purchased" {
		t.Fatalf("manual grocery changed: %+v", item)
	}

	if err := correctGrocerySource(&plan, "a:0:3", "1 tsp salt"); err != nil {
		t.Fatal(err)
	}
	if item := find(groceryKey("salt", "tsp")); item.Review || item.Min != 1.5 || item.Sources[0].Original != "salt to taste" {
		t.Fatalf("correction should scale and retain its source: %+v", item)
	}
}

func TestMealScaleUsesRecipeYieldWithoutAnOverride(t *testing.T) {
	four, six, batch := "Serves 4", "6 servings", "makes 24 cookies"
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{
		{ID: "four", Yield: &four, Ingredients: []store.IngredientGroup{{Items: []string{"1 onion"}}}},
		{ID: "six", Yield: &six, Ingredients: []store.IngredientGroup{{Items: []string{"2 onions"}}}},
		{ID: "batch", Yield: &batch, Ingredients: []store.IngredientGroup{{Items: []string{"3 eggs"}}}},
	}}
	assertOnions := func(want float64) {
		t.Helper()
		buildGroceries(&plan)
		if len(plan.Groceries) != 2 || plan.Groceries[0].Min != want || plan.Groceries[1].Min != 3 {
			t.Fatalf("expected %v onions and 3 eggs, got %+v", want, plan.Groceries)
		}
	}

	assertOnions(3)
	plan.Meals[0].Servings = 8
	assertOnions(4)
	plan.DefaultServings = 3
	assertOnions(3)
	plan.DefaultServings = 0
	plan.Meals[0].Servings = 0
	assertOnions(3)
}

func TestSampleWeeklyGroceries(t *testing.T) {
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{
		{ID: "crunchwrap", Title: "Homemade Crunchwrap Supreme", Ingredients: []store.IngredientGroup{{Items: []string{
			"1 lb ground meat", "1 packet taco seasoning mix", "6 burrito size flour tortillas",
			"6 tostada shells", "Nacho Cheese", "1 cup sour cream", "2 cups shredded lettuce",
			"1 diced tomato", "1 cup shredded mexican cheese blend",
		}}}},
		{ID: "barbacoa", Title: "Barbacoa Tacos", Ingredients: []store.IngredientGroup{{Items: []string{
			"2 pounds chuck roast, fat trimmed and cut into 1-2 inch chunks", "1 white onion, diced",
			"4 cloves garlic, chopped", "1/2 cup beef broth or beer or water",
			"4 chipotle chilies in adobo sauce, chopped (or to taste)", "12 small corn tortillas, warmed",
			"1/4 cup cilantro, torn", "1/2 cup onion, diced", "3 bay leaves",
		}}}},
		{ID: "stew", Title: "Guinness Beef Stew", Ingredients: []store.IngredientGroup{{Items: []string{
			"4 strips bacon (, diced)", "3.5 lbs beef chuck (, cut into 2\" cubes)",
			"1 large yellow onion (, diced)", "3 carrots (, chopped)", "2 celery ribs (, chopped)",
			"1/4 head green cabbage (, chopped)", "4 garlic cloves (, minced)",
			"1 lb baby gold potatoes (, halved)", "2 cups frozen peas ((optional) )",
			"kosher salt and freshly cracked black pepper (, to taste)", "2 bay leaves",
			"1/4 cup all purpose flour", "3-4 cups beef broth", "2 cups Guinness stout*",
		}}}},
	}}
	buildGroceries(&plan)
	find := func(name, unit string) store.GroceryItem {
		t.Helper()
		for _, item := range plan.Groceries {
			if item.Name == name && item.Unit == unit {
				return item
			}
		}
		t.Fatalf("grocery %q (%s) is missing", name, unit)
		return store.GroceryItem{}
	}
	assert := func(name, unit string, min, max float64, aisle, kind string, sources int) {
		t.Helper()
		item := find(name, unit)
		if item.Min != min || item.Max != max || item.Aisle != aisle || item.Kind != kind || len(item.Sources) != sources {
			t.Errorf("unexpected grocery for %q: %+v", name, item)
		}
	}

	assert("beef chuck roast", "lb", 5.5, 5.5, "Meat & seafood", "", 2)
	assert("garlic", "clove", 8, 8, "Produce", "", 2)
	assert("bay leaves", "", 5, 5, "Pantry", "", 2)
	assert("small corn tortilla", "", 12, 12, "Tortillas & shells", "", 1)
	assert("burrito-size flour tortilla", "", 6, 6, "Tortillas & shells", "", 1)
	assert("tostada shell", "", 6, 6, "Tortillas & shells", "", 1)
	assert("all-purpose flour", "cup", .25, .25, "Pantry", "", 1)
	assert("sour cream", "cup", 1, 1, "Dairy & eggs", "", 1)
	assert("tomato", "", 1, 1, "Produce", "", 1)
	assert("ground meat", "lb", 1, 1, "Meat & seafood", "", 1)
	assert("guinness stout", "cup", 2, 2, "Beverages", "", 1)
	assert("frozen peas", "cup", 2, 2, "Frozen", groceryOptional, 1)
	assert("nacho cheese", "", 0, 0, "Pantry", groceryUnmeasured, 1)
	assert("kosher salt and freshly cracked black pepper", "", 0, 0, "Pantry", groceryPantryPrompt, 1)
	assert("chipotle chilies in adobo sauce", "", 4, 4, "Pantry", "", 1)
	if !find("chipotle chilies in adobo sauce", "").Sources[0].ToTaste {
		t.Fatal("chipotle adjustment to taste should stay visible")
	}
	for _, onion := range []store.GroceryItem{
		find("white onion", ""), find("onion", "cup"), find("large yellow onion", ""),
	} {
		if onion.Group != "Onions" || len(onion.Sources) != 1 {
			t.Errorf("onions should group without merging: %+v", onion)
		}
	}
	for _, item := range plan.Groceries {
		if item.Review || item.Aisle == "Other" && item.Kind != groceryChoice {
			t.Errorf("unexpected unresolved sample row: %+v", item)
		}
	}

	choice := find("beef broth or beer or water", "cup").Sources[0]
	if !slices.Equal(choice.Options, []string{"beef broth", "beer", "water"}) {
		t.Fatalf("unexpected alternatives: %+v", choice.Options)
	}
	if err := chooseGrocerySource(&plan, choice.ID, "milk"); err == nil {
		t.Fatal("accepted a choice outside the recipe's alternatives")
	}
	if err := chooseGrocerySource(&plan, choice.ID, "beef broth"); err != nil {
		t.Fatal(err)
	}
	assert("beef broth", "cup", 3.5, 4.5, "Pantry", "", 2)
	if err := chooseGrocerySource(&plan, choice.ID, "beer"); err != nil {
		t.Fatal(err)
	}
	assert("beef broth", "cup", 3, 4, "Pantry", "", 1)
	assert("beer", "cup", .5, .5, "Beverages", "", 1)
	if err := chooseGrocerySource(&plan, choice.ID, ""); err != nil {
		t.Fatal(err)
	}
	assert("beef broth or beer or water", "cup", .5, .5, "Other", groceryChoice, 1)
}

func TestRefreshRetainsCoverageWhenAliasesMerge(t *testing.T) {
	lines := []string{"2 lb chuck roast", "3.5 lb beef chuck"}
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{
		{ID: "meal", Ingredients: []store.IngredientGroup{{Items: lines}}},
	}, Groceries: []store.GroceryItem{
		{
			ID: groceryKey("chuck roast", "lb"), Name: "chuck roast", Unit: "lb", Min: 2, Max: 2, Status: "pantry",
			Sources: []store.GrocerySource{{ID: "meal:0:0", Original: lines[0], Display: lines[0], Min: 2, Max: 2}},
		},
		{
			ID: groceryKey("beef chuck", "lb"), Name: "beef chuck", Unit: "lb", Min: 3.5, Max: 3.5, Status: "pantry",
			Sources: []store.GrocerySource{{ID: "meal:0:1", Original: lines[1], Display: lines[1], Min: 3.5, Max: 3.5}},
		},
		{ID: "manual", Name: "Bread", Status: "purchased", Manual: true},
	}}

	buildGroceries(&plan)
	if len(plan.Groceries) != 2 || plan.Groceries[0].Status != "purchased" {
		t.Fatalf("refresh should preserve the manual item: %+v", plan.Groceries)
	}
	roast := plan.Groceries[1]
	if roast.Aisle != "Meat & seafood" || roast.Min != 5.5 || roast.Status != "pantry" || roast.Recheck {
		t.Fatalf("refresh should combine covered amounts and keep the checkmark: %+v", roast)
	}
}

func TestPackageCountAndGroundBeefRatios(t *testing.T) {
	const flatbread = "1-2 packages Flatout FolidIt Flatbread (Ancient Grains***)"
	const fullRatio = "2 pounds ground beef, (80 percent lean/20 percent fat)"
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{{
		ID: "meal",
		Ingredients: []store.IngredientGroup{{Items: []string{
			flatbread,
			"1 package (8 oz each) flatout foldit ancient grains flatbread",
			fullRatio,
			"1 lb 80/20 ground beef",
			"½ lb 80% lean ground beef",
			"2 lb ground beef",
			"1 lb ground beef (90/10)",
		}}},
	}}}
	buildGroceries(&plan)
	if len(plan.Groceries) != 5 {
		t.Fatalf("expected two separate packages and three beef ratios: %+v", plan.Groceries)
	}
	unsized, sized := plan.Groceries[0], plan.Groceries[1]
	if unsized.Review || unsized.Name != ancientGrainsFlatbread || unsized.Aisle != "Tortillas & shells" ||
		unsized.Min != 1 || unsized.Max != 2 || unsized.Unit != "package" || unsized.PackageSize != "" ||
		unsized.Sources[0].Original != flatbread {
		t.Fatalf("unsized flatbread did not preserve the count and original product: %+v", unsized)
	}
	if sized.PackageSize != "8 oz" || sized.Min != 1 || len(sized.Sources) != 1 {
		t.Fatalf("sized package merged with an unknown size: %+v", sized)
	}
	eighty, unspecified, ninety := plan.Groceries[2], plan.Groceries[3], plan.Groceries[4]
	if eighty.Review || eighty.Name != "ground beef 80% lean" || eighty.Aisle != "Meat & seafood" ||
		eighty.Min != 3.5 || len(eighty.Sources) != 3 {
		t.Fatalf("explicit 80/20 forms did not combine: %+v", eighty)
	}
	if unspecified.Name != "ground beef" || unspecified.Min != 2 || len(unspecified.Sources) != 1 ||
		ninety.Name != "ground beef 90% lean" || ninety.Min != 1 || len(ninety.Sources) != 1 {
		t.Fatalf("beef with an unspecified or different ratio merged: %+v, %+v", unspecified, ninety)
	}
	if item, _, _ := interpretGrocery("80/20 ground beef", ""); item.Kind != groceryUnmeasured || item.Max != 0 {
		t.Errorf("treated a standalone ratio as an amount: %+v", item)
	}
	if item, ok := parseGrocery("2 lb ground beef (80 percent lean/10 percent fat)"); ok {
		t.Errorf("accepted conflicting percentages: %+v", item)
	}
}
