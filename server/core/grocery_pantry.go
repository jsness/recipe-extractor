package core

import (
	"strings"

	"github.com/jsness/recipe-extractor/server/store"
)

// GroceryRemaining reports what is left to buy after pantry and purchase coverage.
func GroceryRemaining(item store.GroceryItem) (float64, float64) {
	if item.Status == "pantry" || item.Status == "purchased" || !hasGroceryQuantity(item) {
		return 0, 0
	}
	covered := item.OnHand + item.Purchased
	return groceryShortfall(item.Min, covered), groceryShortfall(item.Max, covered)
}

// GroceryPurchased also reads the amount implied by an older purchase checkmark.
// An older range has no exact purchase amount, so only credit its lower bound.
func GroceryPurchased(item store.GroceryItem) float64 {
	if item.Purchased == 0 && item.Status == "purchased" && hasGroceryQuantity(item) {
		return groceryShortfall(item.Min, item.OnHand)
	}
	return item.Purchased
}

func groceryShortfall(required, covered float64) float64 {
	if !increased(required, covered) {
		return 0
	}
	return required - covered
}

func hasGroceryQuantity(item store.GroceryItem) bool {
	return !item.Review && !item.Manual && item.Kind != groceryChoice && item.Max > 0
}

func measuredGroceryStatus(item *store.GroceryItem) string {
	if groceryShortfall(item.Max, item.OnHand) == 0 {
		return "pantry"
	}
	if groceryShortfall(item.Max, item.OnHand+item.Purchased) == 0 {
		return "purchased"
	}
	return shoppingNeeded
}

func enteredGroceryAmount(value string) (float64, bool) {
	value = strings.Join(strings.Fields(fractions.Replace(value)), " ")
	if value == "" {
		return 0, true
	}
	if amountPattern.FindString(value) != value {
		return 0, false
	}
	return numericAmount(value)
}

func setPantryAmount(item *store.GroceryItem, value string) error {
	if !hasGroceryQuantity(*item) {
		return invalidPlan("Set the grocery quantity before entering an amount on hand.")
	}
	onHand, ok := enteredGroceryAmount(value)
	if !ok {
		return invalidPlan("Enter a number or fraction from 0 to 1,000,000,000.")
	}
	item.Purchased = GroceryPurchased(*item)
	item.OnHand = onHand
	setGroceryStatus(item, measuredGroceryStatus(item))
	return nil
}

func recordGroceryPurchase(item *store.GroceryItem, value string) error {
	if !hasGroceryQuantity(*item) || item.Status != shoppingNeeded {
		return invalidPlan("This grocery item does not have an amount to buy.")
	}
	purchased, ok := enteredGroceryAmount(value)
	if !ok || purchased == 0 || item.Purchased+purchased > 1e9 {
		return invalidPlan("Enter a positive purchase amount. Total purchases must be at most 1,000,000,000.")
	}
	item.Purchased += purchased
	setGroceryStatus(item, measuredGroceryStatus(item))
	return nil
}

func setGroceryStatus(item *store.GroceryItem, status string) {
	item.Status = status
	item.Recheck = false
	item.PreviousMin, item.PreviousMax = 0, 0
}
