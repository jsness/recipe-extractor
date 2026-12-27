package core

import (
	"crypto/sha256"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jsness/recipe-extractor/server/store"
)

const (
	shoppingNeeded         = "needed"
	groceryChoice          = "choice"
	groceryOptional        = "optional"
	groceryPantryPrompt    = "pantry_prompt"
	groceryUnmeasured      = "unmeasured"
	ancientGrainsFlatbread = "flatout foldit ancient grains flatbread"
)

var (
	servingPattern         = regexp.MustCompile(`(?i)^(?:serves\s+)?([0-9]+)(?:\s+(?:servings?|people|persons?))?$`)
	numberPattern          = `(?:[0-9]+\s+[0-9]+/[0-9]+|[0-9]+/[0-9]+|[0-9]*\.[0-9]+|[0-9]+)`
	rangePattern           = regexp.MustCompile(`(?i)^(` + numberPattern + `)\s*(?:[-–—]|\bto\b)\s*(` + numberPattern + `)`)
	amountPattern          = regexp.MustCompile(`^(` + numberPattern + `)`)
	packageUnits           = `(?:cans?|jars?|packages?|bags?|bottles?|packets?)`
	explicitPackagePattern = regexp.MustCompile(`^(` + packageUnits + `) \(([^()]+) each\) (.+)$`)
	unsizedPackagePattern  = regexp.MustCompile(`^packages? (.+)$`)
	ancientGrainsPattern   = regexp.MustCompile(`^flatout fol(?:d|id)it flatbread \(ancient grains\**\)$`)
	groundBeefRatioPattern = regexp.MustCompile(`^([0-9]{1,2})(?:\s*/\s*([0-9]{1,2})|\s*(?:%|percent)\s+lean(?:\s*/\s*([0-9]{1,2})\s*(?:%|percent)\s+fat)?)$`)
	packageSizePattern     = regexp.MustCompile(`^(` + numberPattern + `) (fl oz|[a-z]+\.?)$`)
	packagePattern         = regexp.MustCompile(`(?i)\([[:space:]]*[0-9]|\b(?:cans?|jars?|packages?|bags?|bottles?)\b|[0-9]\s*[-–]\s*(?:oz|ounce|g|gram|lb|pound)\b`)
	ambiguousUnit          = regexp.MustCompile(`^(?:c|t|pinch(?:es)?|dash(?:es)?|handfuls?|sticks?)(?:[. ]|$)`)
	prepWrapper            = regexp.MustCompile(`\s*\(,\s*(.+)\)$`)
	knownPrep              = regexp.MustCompile(`^(?:(?:fat )?trimmed and )?(?:cut into|cut in) [0-9]+(?:[–-][0-9]+)?(?:[ -]inch|") (?:chunks|cubes|pieces)$`)
	optionalSuffix         = regexp.MustCompile(`(?:[, (]+\s*)optional[ )]*$`)
	tasteSuffix            = regexp.MustCompile(`(?:[, (]+\s*)(?:or )?to taste[ )]*$`)
	optionName             = regexp.MustCompile(`^[\p{L}][\p{L} -]*$`)
	choicePattern          = regexp.MustCompile(`(?i)\b(?:or|to taste|as needed|divided|optional|plus more)\b`)
	fractions              = strings.NewReplacer(
		"¼", " 1/4", "½", " 1/2", "¾", " 3/4", "⅐", " 1/7",
		"⅑", " 1/9", "⅒", " 1/10", "⅓", " 1/3", "⅔", " 2/3",
		"⅕", " 1/5", "⅖", " 2/5", "⅗", " 3/5", "⅘", " 4/5",
		"⅙", " 1/6", "⅚", " 5/6", "⅛", " 1/8", "⅜", " 3/8",
		"⅝", " 5/8", "⅞", " 7/8", "⁄", "/",
	)
)

type groceryUnit struct {
	name   string
	factor float64
}

var groceryUnits = map[string]groceryUnit{
	"g": {"g", 1}, "gram": {"g", 1}, "grams": {"g", 1},
	"kg": {"g", 1000}, "kilogram": {"g", 1000}, "kilograms": {"g", 1000},
	"ml": {"mL", 1}, "milliliter": {"mL", 1}, "milliliters": {"mL", 1},
	"l": {"mL", 1000}, "liter": {"mL", 1000}, "liters": {"mL", 1000},
	"oz": {"oz", 1}, "ounce": {"oz", 1}, "ounces": {"oz", 1},
	"lb": {"lb", 1}, "lbs": {"lb", 1}, "pound": {"lb", 1}, "pounds": {"lb", 1},
	"cup": {"cup", 1}, "cups": {"cup", 1},
	"tsp": {"tsp", 1}, "teaspoon": {"tsp", 1}, "teaspoons": {"tsp", 1},
	"tbsp": {"tbsp", 1}, "tablespoon": {"tbsp", 1}, "tablespoons": {"tbsp", 1},
	"clove": {"clove", 1}, "cloves": {"clove", 1},
	"bunch": {"bunch", 1}, "bunches": {"bunch", 1},
	"sprig": {"sprig", 1}, "sprigs": {"sprig", 1},
	"stalk": {"stalk", 1}, "stalks": {"stalk", 1},
	"head": {"head", 1}, "heads": {"head", 1},
	"slice": {"slice", 1}, "slices": {"slice", 1},
	"strip": {"strip", 1}, "strips": {"strip", 1},
	"packet": {"packet", 1}, "packets": {"packet", 1},
}

var ingredientAliases = map[string]string{
	"onions": "onion", "red onions": "red onion", "yellow onions": "yellow onion",
	"white onions": "white onion", "green onions": "green onion",
	"tomatoes": "tomato", "carrots": "carrot", "eggs": "egg",
	"large eggs": "large egg", "lemons": "lemon",
	"limes": "lime", "potatoes": "potato", "bell peppers": "bell pepper",
	"chicken breasts": "chicken breast", "avocados": "avocado", "apples": "apple",
	"cucumbers": "cucumber", "shallots": "shallot",
	"beef chuck": "beef chuck roast", "chuck roast": "beef chuck roast",
	"all purpose flour":            "all-purpose flour",
	"small corn tortillas":         "small corn tortilla",
	"burrito size flour tortillas": "burrito-size flour tortilla",
	"burrito-size flour tortillas": "burrito-size flour tortilla",
	"tostada shells":               "tostada shell",
}

var groceryAisles = map[string]string{
	"onion": "Produce", "red onion": "Produce", "yellow onion": "Produce",
	"white onion": "Produce", "green onion": "Produce", "bell pepper": "Produce",
	"garlic": "Produce", "tomato": "Produce", "carrot": "Produce", "potato": "Produce",
	"lemon": "Produce", "lime": "Produce", "avocado": "Produce", "apple": "Produce",
	"cucumber": "Produce", "shallot": "Produce", "parsley": "Produce",
	"egg": "Dairy & eggs", "large egg": "Dairy & eggs", "milk": "Dairy & eggs",
	"butter": "Dairy & eggs", "heavy cream": "Dairy & eggs", "cream": "Dairy & eggs",
	"chicken breast": "Meat & seafood", "ground beef": "Meat & seafood",
	"flour": "Pantry", "all-purpose flour": "Pantry", "sugar": "Pantry",
	"rice": "Pantry", "olive oil": "Pantry", "salt": "Pantry",
	"large yellow onion": "Produce", "cilantro": "Produce", "celery": "Produce",
	"green cabbage": "Produce", "baby gold potatoes": "Produce", "shredded lettuce": "Produce",
	"fresh lime juice": "Produce", "thyme sprigs": "Produce",
	"shredded mexican cheese blend": "Dairy & eggs", "sour cream": "Dairy & eggs",
	"beef chuck roast": "Meat & seafood", "ground meat": "Meat & seafood", "bacon": "Meat & seafood",
	"frozen peas": "Frozen", "beer": "Beverages", "guinness stout": "Beverages",
	"strong brewed coffee": "Beverages",
	"nacho cheese":         "Pantry", "taco seasoning mix": "Pantry", "oil": "Pantry",
	"ground cumin": "Pantry", "oregano": "Pantry", "apple cider vinegar": "Pantry",
	"pepper": "Pantry", "ground cloves": "Pantry", "bay leaves": "Pantry",
	"tomato paste": "Pantry", "beef broth": "Pantry", "water": "Pantry",
	"chipotle chilies in adobo sauce": "Pantry",
	"small corn tortilla":             "Tortillas & shells", "burrito-size flour tortilla": "Tortillas & shells",
	"tostada shell": "Tortillas & shells", ancientGrainsFlatbread: "Tortillas & shells",
}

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

func mealScale(meal store.PlannedMeal, defaultServings int) float64 {
	original := meal.BaseServings
	if original == 0 {
		original = DetectedServings(meal.Yield)
	}
	target := meal.Servings
	if target == 0 {
		target = defaultServings
	}
	if original == 0 || target == 0 {
		return 1
	}
	return float64(target) / float64(original)
}

func numericAmount(text string) (float64, bool) {
	var total float64
	for _, part := range strings.Fields(text) {
		numerator, denominator, fraction := strings.Cut(part, "/")
		value, err := strconv.ParseFloat(numerator, 64)
		if err != nil {
			return 0, false
		}
		if fraction {
			by, err := strconv.ParseFloat(denominator, 64)
			if err != nil || by <= 0 {
				return 0, false
			}
			value /= by
		}
		total += value
	}
	return total, total >= 0 && total <= 1e9
}

func parseGrocery(text string) (store.GroceryItem, bool) {
	line := normalizeGroceryLine(text)
	if groundBeefLean(line) != 0 {
		return store.GroceryItem{}, false
	}
	match := rangePattern.FindStringSubmatch(line)
	if match == nil {
		match = amountPattern.FindStringSubmatch(line)
	}
	if match == nil {
		return store.GroceryItem{}, false
	}
	min, ok := numericAmount(match[1])
	if !ok || min == 0 {
		return store.GroceryItem{}, false
	}
	max := min
	if len(match) == 3 {
		max, ok = numericAmount(match[2])
		if !ok || max < min {
			return store.GroceryItem{}, false
		}
	}

	rest := strings.TrimSpace(line[len(match[0]):])
	rest = strings.TrimSpace(strings.TrimLeft(rest, "-–—"))
	if rest == "" || !unicode.IsLetter([]rune(rest)[0]) || choicePattern.MatchString(rest) || ambiguousUnit.MatchString(rest) {
		return store.GroceryItem{}, false
	}

	unit := groceryUnit{factor: 1}
	packageSize := ""
	if pack := explicitPackagePattern.FindStringSubmatch(rest); pack != nil {
		packageSize = normalizePackageSize(pack[2])
		if packageSize == "" || !unicode.IsLetter([]rune(pack[3])[0]) {
			return store.GroceryItem{}, false
		}
		unit.name, rest = strings.TrimSuffix(pack[1], "s"), pack[3]
	} else if pack := unsizedPackagePattern.FindStringSubmatch(rest); pack != nil {
		unit.name, rest = "package", strings.TrimPrefix(pack[1], "of ")
		if ancientGrainsPattern.MatchString(rest) {
			rest = ancientGrainsFlatbread
		}
		if rest == "" || !unicode.IsLetter([]rune(rest)[0]) || packagePattern.MatchString(rest) {
			return store.GroceryItem{}, false
		}
	} else {
		var ok bool
		unit, rest, ok = splitGroceryUnit(rest)
		if !ok {
			return store.GroceryItem{}, false
		}
		if lean := groundBeefLean(rest); lean != 0 {
			rest = fmt.Sprintf("ground beef %d%% lean", lean)
		} else if packagePattern.MatchString(line) {
			return store.GroceryItem{}, false
		}
	}
	if name, preparation, comma := strings.Cut(rest, ","); comma {
		if !isPreparation(strings.TrimSpace(preparation)) {
			return store.GroceryItem{}, false
		}
		rest = name
	}
	if strings.ContainsAny(rest, ";()/+") {
		return store.GroceryItem{}, false
	}

	name := strings.TrimSpace(rest)
	if unit.name == "" {
		switch name {
		case "garlic clove", "garlic cloves":
			name, unit.name = "garlic", "clove"
		case "celery rib", "celery ribs":
			name, unit.name = "celery", "rib"
		case "diced tomato":
			name = "tomato"
		}
	}
	item := namedGrocery(name)
	item.Unit, item.PackageSize = unit.name, packageSize
	item.Min, item.Max = min*unit.factor, max*unit.factor
	return item, true
}

func splitGroceryUnit(text string) (groceryUnit, string, bool) {
	word, remaining, hasSpace := strings.Cut(text, " ")
	if word == "fl" || word == "fluid" {
		size, ingredient, found := strings.Cut(remaining, " ")
		switch strings.TrimSuffix(size, ".") {
		case "oz", "ounce", "ounces":
			return groceryUnit{"fl oz", 1}, strings.TrimPrefix(ingredient, "of "), found
		default:
			return groceryUnit{}, "", false
		}
	}
	if unit, known := groceryUnits[strings.TrimSuffix(word, ".")]; known {
		return unit, strings.TrimPrefix(remaining, "of "), hasSpace
	}
	return groceryUnit{factor: 1}, text, true
}

func normalizePackageSize(text string) string {
	parts := packageSizePattern.FindStringSubmatch(text)
	if parts == nil {
		return ""
	}
	amount, ok := numericAmount(parts[1])
	if !ok || amount == 0 {
		return ""
	}
	switch parts[2] {
	case "fl oz":
		return strconv.FormatFloat(amount, 'f', -1, 64) + " fl oz"
	}
	unit := groceryUnits[strings.TrimSuffix(parts[2], ".")]
	switch unit.name {
	case "g", "mL", "lb", "oz":
		return strconv.FormatFloat(amount*unit.factor, 'f', -1, 64) + " " + unit.name
	default:
		return ""
	}
}

func normalizeGroceryLine(text string) string {
	line := strings.ToLower(strings.Join(strings.Fields(fractions.Replace(text)), " "))
	line = strings.TrimRight(line, "* ")
	return prepWrapper.ReplaceAllString(line, ", $1")
}

func isPreparation(text string) bool {
	switch text {
	case "chopped", "diced", "minced", "sliced", "peeled", "grated", "crushed", "melted", "softened",
		"warmed", "torn", "halved", "quartered", "trimmed":
		return true
	}
	return knownPrep.MatchString(text)
}

// groundBeefLean identifies an explicit ratio on an otherwise unqualified
// ground beef name. A bare "ground beef" has no implied lean percentage.
func groundBeefLean(name string) int {
	var ratio string
	if tail, ok := strings.CutPrefix(name, "ground beef"); ok {
		ratio = strings.Trim(tail, " ,()")
	} else if prefix, ok := strings.CutSuffix(name, " ground beef"); ok {
		ratio = strings.TrimSpace(prefix)
	}
	match := groundBeefRatioPattern.FindStringSubmatch(ratio)
	if match == nil {
		return 0
	}
	lean, _ := strconv.Atoi(match[1])
	for _, explicitFat := range match[2:] {
		if explicitFat != "" {
			fat, _ := strconv.Atoi(explicitFat)
			if lean+fat != 100 {
				return 0
			}
		}
	}
	return lean
}

func groundBeefLeanInLine(line string) int {
	line = normalizeGroceryLine(line)
	if lean := groundBeefLean(line); lean != 0 {
		return lean
	}
	amount := rangePattern.FindString(line)
	if amount == "" {
		amount = amountPattern.FindString(line)
	}
	rest := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line[len(amount):]), "-–—"))
	_, name, _ := splitGroceryUnit(rest)
	return groundBeefLean(name)
}

func namedGrocery(name string) store.GroceryItem {
	name = strings.TrimSpace(name)
	if alias, found := ingredientAliases[name]; found {
		name = alias
	}
	aisle := groceryAisles[name]
	if lean := groundBeefLean(name); lean != 0 {
		name = fmt.Sprintf("ground beef %d%% lean", lean)
		aisle = "Meat & seafood"
	}
	if aisle == "" {
		aisle = "Other"
	}
	var group string
	switch name {
	case "onion", "white onion", "yellow onion", "large yellow onion", "red onion":
		group = "Onions"
	}
	return store.GroceryItem{Name: name, Aisle: aisle, Group: group}
}

func interpretGrocery(line, choice string) (store.GroceryItem, []string, bool) {
	normalized := normalizeGroceryLine(line)
	withoutOptional := optionalSuffix.ReplaceAllString(normalized, "")
	optional := withoutOptional != normalized
	withoutTaste := tasteSuffix.ReplaceAllString(withoutOptional, "")
	toTaste := withoutTaste != withoutOptional

	if item, ok := parseGrocery(withoutTaste); ok {
		if optional {
			item.Kind = groceryOptional
		}
		return item, nil, toTaste
	}
	if item, options := groceryAlternatives(withoutTaste, choice); len(options) != 0 {
		return item, options, false
	}
	if toTaste && amountPattern.FindStringIndex(withoutTaste) == nil && optionName.MatchString(withoutTaste) {
		return store.GroceryItem{Name: withoutTaste, Aisle: "Pantry", Kind: groceryPantryPrompt}, nil, true
	}
	item := namedGrocery(withoutTaste)
	if item.Aisle != "Other" {
		item.Kind = groceryUnmeasured
		if optional {
			item.Kind = groceryOptional
		}
		return item, nil, toTaste
	}
	return store.GroceryItem{Name: line, Aisle: "Other", Review: true}, nil, toTaste
}

// Only inherit a quantity when the first alternative gives an explicit
// weight or volume and the other alternatives are plain ingredient names.
func groceryAlternatives(line, choice string) (store.GroceryItem, []string) {
	parts := strings.Split(line, " or ")
	if len(parts) < 2 || len(parts) > 6 {
		return store.GroceryItem{}, nil
	}
	first, ok := parseGrocery(parts[0])
	if !ok || first.PackageSize != "" {
		return store.GroceryItem{}, nil
	}
	switch first.Unit {
	case "g", "mL", "lb", "oz", "fl oz", "cup", "tbsp", "tsp":
	default:
		return store.GroceryItem{}, nil
	}
	options := []string{first.Name}
	for _, part := range parts[1:] {
		if !optionName.MatchString(part) || choicePattern.MatchString(part) || strings.Contains(part, " and ") {
			return store.GroceryItem{}, nil
		}
		name := namedGrocery(part).Name
		if !slices.Contains(options, name) {
			options = append(options, name)
		}
	}
	if len(options) < 2 {
		return store.GroceryItem{}, nil
	}
	item := store.GroceryItem{Name: strings.Join(options, " or "), Aisle: "Other", Kind: groceryChoice}
	if slices.Contains(options, choice) {
		item = namedGrocery(choice)
	}
	item.Unit, item.Min, item.Max = first.Unit, first.Min, first.Max
	return item, options
}

func groceryKey(name, unit string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(name+"\x00"+unit)))
}

func buildGroceries(plan *store.WeeklyPlan) {
	previous := make(map[string]store.GroceryItem, len(plan.Groceries))
	items := make([]store.GroceryItem, 0, len(plan.Groceries))
	for _, item := range plan.Groceries {
		if item.Manual {
			items = append(items, item)
		} else {
			previous[item.ID] = item
		}
	}

	positions := make(map[string]int)
	choices := make(map[string]string)
	refinements := make(map[string]store.IngredientRefinement)
	for _, meal := range plan.Meals {
		scale := mealScale(meal, plan.DefaultServings)
		for groupIndex, group := range meal.Ingredients {
			for itemIndex, original := range group.Items {
				sourceID := fmt.Sprintf("%s:%d:%d", meal.ID, groupIndex, itemIndex)
				line := original
				refinement := plan.IngredientRefinements[sourceID]
				if correction := plan.Corrections[sourceID]; correction != "" {
					line = correction
					refinement = store.IngredientRefinement{}
				} else if refinement.Line != "" && groundBeefLeanInLine(original) == groundBeefLeanInLine(refinement.Line) {
					line = refinement.Line
				}
				choice := plan.Choices[sourceID]
				item, options, toTaste := interpretGrocery(line, choice)
				if refinement != (store.IngredientRefinement{}) {
					item = refineGrocery(item, refinement, len(options) != 0)
					refinements[sourceID] = refinement
				}
				if choice != "" && slices.Contains(options, choice) {
					choices[sourceID] = choice
				}
				item.ID = sourceID
				// Package counts without a size stay separate because packages
				// of the same product can contain different quantities.
				unsizedPackage := item.Unit == "package" && item.PackageSize == ""
				if !item.Review && item.Kind == "" && !unsizedPackage {
					unitKey := item.Unit
					if item.PackageSize != "" {
						unitKey += "\x00" + item.PackageSize
					}
					item.ID = groceryKey(item.Name, unitKey)
				}
				item.Min *= scale
				item.Max *= scale
				item.Sources = []store.GrocerySource{{
					ID: sourceID, Recipe: meal.Title, Group: group.Group,
					Original: original, Display: line, Scale: scale, Min: item.Min, Max: item.Max,
					Options: options, Choice: choices[sourceID], ToTaste: toTaste,
				}}
				if index, found := positions[item.ID]; found {
					items[index].Min += item.Min
					items[index].Max += item.Max
					if items[index].Aisle == "Other" && item.Aisle != "Other" {
						items[index].Aisle = item.Aisle
					}
					items[index].Sources = append(items[index].Sources, item.Sources...)
				} else {
					positions[item.ID] = len(items)
					items = append(items, item)
				}
			}
		}
	}

	bySource := make(map[string]previousGrocerySource)
	for _, item := range previous {
		for _, source := range item.Sources {
			bySource[source.ID] = previousGrocerySource{item: item, source: source}
		}
	}
	for i := range items {
		item := &items[i]
		if item.Manual {
			continue
		}
		old, found := previous[item.ID]
		reconcileGrocery(item, old, found)
		if item.Status == shoppingNeeded {
			// A parser update can rename or merge an item even though its
			// individual requirements were already covered.
			if status := previouslyCovered(item, bySource); status != shoppingNeeded {
				item.Status, item.Recheck = status, false
				item.PreviousMin, item.PreviousMax = 0, 0
			}
		}
	}
	plan.Groceries, plan.Choices, plan.IngredientRefinements = items, choices, refinements
}

type previousGrocerySource struct {
	item   store.GroceryItem
	source store.GrocerySource
}

func previouslyCovered(item *store.GroceryItem, previous map[string]previousGrocerySource) string {
	if item.Review || item.Kind == groceryChoice {
		return shoppingNeeded
	}
	status := shoppingNeeded
	for _, source := range item.Sources {
		old, found := previous[source.ID]
		if !found || old.item.Status == shoppingNeeded || old.item.Review || old.item.Kind != item.Kind ||
			old.item.Unit != item.Unit || old.item.PackageSize != item.PackageSize || old.source.Display != source.Display || old.source.Choice != source.Choice ||
			increased(source.Min, old.source.Min) || increased(source.Max, old.source.Max) {
			return shoppingNeeded
		}
		if status != shoppingNeeded && status != old.item.Status {
			return shoppingNeeded
		}
		status = old.item.Status
	}
	return status
}

func reconcileGrocery(item *store.GroceryItem, old store.GroceryItem, found bool) {
	item.Status = shoppingNeeded
	if !found || old.Kind != item.Kind || old.Review != item.Review || item.Kind == groceryChoice ||
		old.Unit != item.Unit || old.PackageSize != item.PackageSize ||
		((item.Review || item.Kind != "") && old.Name != item.Name) {
		return
	}
	if hasGroceryQuantity(*item) {
		item.OnHand = old.OnHand
		item.Purchased = GroceryPurchased(old)
		if status := measuredGroceryStatus(item); status != shoppingNeeded {
			setGroceryStatus(item, status)
			return
		}
	}
	item.Status, item.Recheck = old.Status, old.Recheck
	item.PreviousMin, item.PreviousMax = old.PreviousMin, old.PreviousMax
	needsRecheck := increased(item.Min, old.Min) || increased(item.Max, old.Max)
	if item.Review && len(old.Sources) != 0 {
		needsRecheck = increased(item.Sources[0].Scale, old.Sources[0].Scale)
	}
	if old.Status != shoppingNeeded && needsRecheck {
		item.Status = shoppingNeeded
		item.Recheck = true
		item.PreviousMin, item.PreviousMax = old.Min, old.Max
	}
}

func increased(current, previous float64) bool {
	return current-previous > math.Max(current, previous)*1e-12
}
