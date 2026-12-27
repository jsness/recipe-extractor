package core

import (
	"testing"

	"github.com/jsness/recipe-extractor/server/store"
)

func TestPartialPantryAmountFollowsServingChanges(t *testing.T) {
	yield := "6 servings"
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{{
		ID: "omelet", Yield: &yield,
		Ingredients: []store.IngredientGroup{{Items: []string{"6 eggs"}}},
	}}}
	buildGroceries(&plan)
	id := plan.Groceries[0].ID
	setAmount := func(value string) {
		t.Helper()
		if err := editGroceryItem(&plan, GroceryEdit{Action: "pantry_amount", ID: id}, value); err != nil {
			t.Fatal(err)
		}
	}
	assertAmounts := func(total, onHand, remaining float64, status string) {
		t.Helper()
		item := plan.Groceries[0]
		min, max := GroceryRemaining(item)
		if item.Max != total || item.OnHand != onHand || min != remaining || max != remaining ||
			item.Status != status {
			t.Fatalf("expected %v required, %v on hand, %v to buy, %s; got %+v with range %v–%v",
				total, onHand, remaining, status, item, min, max)
		}
	}

	setAmount("4")
	assertAmounts(6, 4, 2, shoppingNeeded)
	buildGroceries(&plan)
	assertAmounts(6, 4, 2, shoppingNeeded)
	plan.Meals[0].Servings = 8
	buildGroceries(&plan)
	assertAmounts(8, 4, 4, shoppingNeeded)

	setAmount("9")
	assertAmounts(8, 9, 0, "pantry")
	plan.Meals[0].Servings = 9
	buildGroceries(&plan)
	assertAmounts(9, 9, 0, "pantry")
	plan.Meals[0].Servings = 10
	buildGroceries(&plan)
	assertAmounts(10, 9, 1, shoppingNeeded)
	if !plan.Groceries[0].Recheck {
		t.Fatal("a covered item with a new shortage should be flagged for recheck")
	}

	setAmount("0.0")
	assertAmounts(10, 0, 10, shoppingNeeded)
	setAmount("½")
	assertAmounts(10, .5, 9.5, shoppingNeeded)
	if err := editGroceryItem(&plan, GroceryEdit{Action: "status", ID: id}, "purchased"); err != nil {
		t.Fatal(err)
	}
	assertAmounts(10, .5, 0, "purchased")
	if err := editGroceryItem(&plan, GroceryEdit{Action: "status", ID: id}, shoppingNeeded); err != nil {
		t.Fatal(err)
	}
	assertAmounts(10, .5, 9.5, shoppingNeeded)
	setAmount("")
	assertAmounts(10, 0, 10, shoppingNeeded)
}

func TestPartialPantryAmountsRejectInvalidValues(t *testing.T) {
	item := store.GroceryItem{Max: 6, Min: 6, OnHand: 4, Status: shoppingNeeded}
	for _, value := range []string{"-1", "1/0", "2-4", "4 eggs", "1e10", "1000000001"} {
		if err := setPantryAmount(&item, value); err == nil || item.OnHand != 4 {
			t.Errorf("invalid pantry amount %q changed the item: %+v, %v", value, item, err)
		}
	}
	unmeasured := store.GroceryItem{Kind: groceryUnmeasured}
	if err := setPantryAmount(&unmeasured, "4"); err == nil {
		t.Fatal("accepted a pantry amount without a measured grocery item")
	}
}

func TestPurchaseQuantitySurvivesServingChanges(t *testing.T) {
	yield := "6 servings"
	garlic := []store.IngredientGroup{{Items: []string{"4 cloves garlic"}}}
	plan := store.WeeklyPlan{Meals: []store.PlannedMeal{
		{ID: "barbacoa", Yield: &yield, Ingredients: garlic},
		{ID: "stew", Yield: &yield, Ingredients: garlic},
	}}
	buildGroceries(&plan)
	id := plan.Groceries[0].ID
	edit := func(action, value string) {
		t.Helper()
		if err := editGroceryItem(&plan, GroceryEdit{Action: action, ID: id}, value); err != nil {
			t.Fatal(err)
		}
	}
	assert := func(status string, purchased, left float64, recheck bool) {
		t.Helper()
		item := plan.Groceries[0]
		min, max := GroceryRemaining(item)
		if item.Status != status || item.OnHand != 6 || item.Purchased != purchased ||
			min != left || max != left || item.Recheck != recheck {
			t.Fatalf("expected %s with %v purchased and %v left, got %+v (%v–%v left)",
				status, purchased, left, item, min, max)
		}
	}

	edit("pantry_amount", "6")
	edit("status", "purchased")
	assert("purchased", 2, 0, false)

	plan.Meals[0].Servings = 9
	buildGroceries(&plan)
	assert(shoppingNeeded, 2, 2, true)
	buildGroceries(&plan)
	assert(shoppingNeeded, 2, 2, true)

	edit("status", "purchased")
	assert("purchased", 4, 0, false)
	edit("status", shoppingNeeded)
	assert(shoppingNeeded, 0, 4, false)
}

func TestLegacyPurchaseCheckmarkCreditsOriginalQuantity(t *testing.T) {
	previous := store.GroceryItem{
		Min: 8, Max: 8, OnHand: 6, Status: "purchased",
	}
	current := store.GroceryItem{Min: 10, Max: 10}
	reconcileGrocery(&current, previous, true)
	_, remaining := GroceryRemaining(current)
	if current.Purchased != 2 || remaining != 2 || current.Status != shoppingNeeded {
		t.Fatalf("a legacy checkmark should credit the checked-off amount: %+v, %v remaining", current, remaining)
	}
}

func TestRecordActualPurchaseForGroceryRange(t *testing.T) {
	item := store.GroceryItem{Min: 3.5, Max: 4.5, OnHand: 2.5, Status: shoppingNeeded}
	if err := recordGroceryPurchase(&item, "1"); err != nil {
		t.Fatal(err)
	}
	min, max := GroceryRemaining(item)
	if item.Status != shoppingNeeded || item.Purchased != 1 || min != 0 || max != 1 {
		t.Fatalf("first purchase should leave at most one unit: %+v, %v–%v remaining", item, min, max)
	}
	if err := recordGroceryPurchase(&item, "1"); err != nil {
		t.Fatal(err)
	}
	if item.Status != "purchased" || item.Purchased != 2 {
		t.Fatalf("second purchase should complete the range: %+v", item)
	}
}
