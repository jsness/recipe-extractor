package core

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/jsness/recipe-extractor/server/extractor"
	"github.com/jsness/recipe-extractor/server/store"
)

const groceryOrganizationBatch = 100

var (
	shoppingName      = regexp.MustCompile(`^[\p{L}][\p{L}\p{N} .%'’&-]*$`)
	shoppingQualifier = regexp.MustCompile(`\b(?:fresh|frozen|dried|canned|salted|unsalted|boneless|bone-in|skinless|smoked|fire-roasted|ground|whole|low sodium|reduced sodium)\b`)
	sourcePackageSize = regexp.MustCompile(`^\(([0-9]+(?:\.[0-9]+)?)\s*[- ]\s*([a-z]+)\)`)
)

func (a *App) organizeGroceries(ctx context.Context, plan *store.WeeklyPlan) error {
	if !a.GrocerySuggestionsAvailable() {
		return ErrGrocerySuggestionsUnavailable
	}
	lines, sources, names := groceryOrganizationInput(*plan)
	if len(lines) == 0 {
		return invalidPlan("This week has no recipe ingredients available to organize.")
	}

	if plan.IngredientRefinements == nil {
		plan.IngredientRefinements = make(map[string]store.IngredientRefinement)
	}
	for batch := range slices.Chunk(lines, groceryOrganizationBatch) {
		edits, err := a.groceryModel.OrganizeGroceries(ctx, batch, names)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrGrocerySuggestionProvider, err)
		}
		seen := make(map[int]bool)
		for _, edit := range edits {
			if edit.ID < batch[0].ID || edit.ID > batch[len(batch)-1].ID || seen[edit.ID] {
				continue
			}
			seen[edit.ID] = true
			input, sourceID := lines[edit.ID-1], sources[edit.ID-1]
			refinement := validatedGroceryRefinement(input, edit)
			if refinement == (store.IngredientRefinement{}) {
				continue
			}
			plan.IngredientRefinements[sourceID] = refinement
			if refinement.Name != "" && !slices.Contains(names, refinement.Name) {
				names = append(names, refinement.Name)
			}
		}
	}
	buildGroceries(plan)
	return nil
}

func groceryOrganizationInput(plan store.WeeklyPlan) ([]extractor.GroceryListInput, []string, []string) {
	var lines []extractor.GroceryListInput
	var sources, names []string
	for _, item := range plan.Groceries {
		if !item.Review && !item.Manual && item.Kind == "" && !slices.Contains(names, item.Name) {
			names = append(names, item.Name)
		}
		// Keep tracked rows and deliberate choices stable when aliases change.
		if item.Manual || item.Status != shoppingNeeded || item.OnHand != 0 || item.Purchased != 0 || item.Recheck {
			continue
		}
		for _, source := range item.Sources {
			if plan.Corrections[source.ID] != "" || len(source.Options) != 0 ||
				strings.TrimSpace(source.Original) == "" || len(source.Original) > 500 {
				continue
			}
			input := extractor.GroceryListInput{ID: len(lines) + 1, Line: source.Original}
			parsed, _, _ := interpretGrocery(source.Original, "")
			if !parsed.Review {
				input.Name = parsed.Name
				input.Aisle = parsed.Aisle
			}
			lines, sources = append(lines, input), append(sources, source.ID)
		}
	}
	return lines, sources, names
}

func validatedGroceryRefinement(input extractor.GroceryListInput, edit extractor.GroceryListEdit) store.IngredientRefinement {
	name := strings.ToLower(strings.Join(strings.Fields(edit.Name), " "))
	if !shoppingName.MatchString(name) || len(name) > 140 || choicePattern.MatchString(name) {
		name = ""
	}
	aisle := edit.Aisle
	switch aisle {
	case "Produce", "Meat & seafood", "Dairy & eggs", "Pantry", "Frozen", "Beverages",
		"Tortillas & shells", "Bakery", "Deli", "Other":
	default:
		aisle = ""
	}

	if input.Name != "" {
		// A model can change a shopping label, but it cannot rewrite a parsed measurement.
		if name == input.Name || !sameShoppingQualifiers(input.Name, name) ||
			groundBeefLean(input.Name) != groundBeefLean(name) {
			name = ""
		}
		if aisle == input.Aisle || aisle == "Other" {
			aisle = ""
		}
		return store.IngredientRefinement{Name: name, Aisle: aisle}
	}

	line := strings.TrimSpace(edit.Line)
	if line != "" && len(line) <= 500 && !strings.ContainsAny(line, "\r\n\x00") &&
		sameLeadingGroceryAmount(input.Line, line) && groundBeefLeanInLine(input.Line) == groundBeefLeanInLine(line) {
		item, options, _ := interpretGrocery(line, "")
		if !item.Review && compatibleGroceryMeasurement(input.Line, line, item.PackageSize) {
			if len(options) > 0 {
				name, aisle = "", ""
			}
			return store.IngredientRefinement{Line: line, Name: name, Aisle: aisle}
		}
	}
	if name != "" && amountPattern.FindString(normalizeGroceryLine(input.Line)) == "" {
		return store.IngredientRefinement{Name: name, Aisle: aisle}
	}
	return store.IngredientRefinement{}
}

func sameLeadingGroceryAmount(before, after string) bool {
	read := func(line string) []string {
		line = normalizeGroceryLine(line)
		if match := rangePattern.FindStringSubmatch(line); match != nil {
			return match[1:]
		}
		if match := amountPattern.FindStringSubmatch(line); match != nil {
			return match[1:]
		}
		return nil
	}
	a, b := read(before), read(after)
	if len(a) != len(b) {
		return false
	}
	for i, value := range a {
		x, xOK := numericAmount(value)
		y, yOK := numericAmount(b[i])
		if !xOK || !yOK || increased(x, y) || increased(y, x) {
			return false
		}
	}
	return true
}

func sameShoppingQualifiers(before, after string) bool {
	a := shoppingQualifier.FindAllString(before, -1)
	b := shoppingQualifier.FindAllString(after, -1)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func compatibleGroceryMeasurement(before, after, packageSize string) bool {
	remainder := func(line string) string {
		line = normalizeGroceryLine(line)
		if match := rangePattern.FindString(line); match != "" {
			return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line[len(match):]), "-–—"))
		}
		match := amountPattern.FindString(line)
		return strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line[len(match):]), "-–—"))
	}
	old := remainder(before)
	if size := sourcePackageSize.FindStringSubmatch(old); size != nil {
		expected := normalizePackageSize(size[1] + " " + size[2])
		return expected != "" && expected == packageSize
	}
	a, _, ok := splitGroceryUnit(old)
	if !ok || a.name == "" {
		return true
	}
	b, _, ok := splitGroceryUnit(remainder(after))
	return ok && a == b
}

func refineGrocery(item store.GroceryItem, refinement store.IngredientRefinement, hasChoices bool) store.GroceryItem {
	if hasChoices || item.Kind == groceryPantryPrompt ||
		(item.Review && amountPattern.FindString(normalizeGroceryLine(item.Name)) != "") {
		return item
	}
	if refinement.Name != "" && groundBeefLean(item.Name) == groundBeefLean(refinement.Name) &&
		item.Name != ancientGrainsFlatbread {
		named := namedGrocery(refinement.Name)
		item.Name, item.Group = named.Name, named.Group
		if named.Aisle != "Other" {
			item.Aisle = named.Aisle
		}
		if item.Review {
			item.Review, item.Kind = false, groceryUnmeasured
		}
	}
	if refinement.Aisle != "" && groundBeefLean(item.Name) == 0 && item.Name != ancientGrainsFlatbread {
		item.Aisle = refinement.Aisle
	}
	return item
}
