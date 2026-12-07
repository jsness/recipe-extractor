package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type jsonldExtractor struct {
	fallback Extractor
	logger   *log.Logger
}

func NewJSONLDExtractor(fallback Extractor, logger *log.Logger) Extractor {
	return &jsonldExtractor{fallback: fallback, logger: logger}
}

func (e *jsonldExtractor) NormalizeRecipe(ctx context.Context, input Input) (Recipe, error) {
	recipe, err := selectJSONLDRecipe(input.JSONLD, input.Ingredients)
	if err == nil {
		e.logger.Printf("json-ld parse succeeded")
		return recipe, nil
	}
	if e.fallback != nil {
		e.logger.Printf("json-ld parse failed, falling back to LLM: %s", err.Error())
		return e.fallback.NormalizeRecipe(ctx, input)
	}
	e.logger.Printf("json-ld parse failed, no LLM configured: %s", err.Error())
	return Recipe{}, fmt.Errorf("%w: could not extract recipe from structured data: %s", ErrInvalidRecipe, err.Error())
}

// jsonldCandidate is a Recipe node collected while walking a JSON-LD document.
type jsonldCandidate struct {
	node map[string]json.RawMessage
	id   string
}

// jsonldMainEntityRef records a mainEntity entity from a WebPage or Article:
// either an inline Recipe object or an @id reference that must be resolved
// against the Recipe nodes collected from the whole document.
type jsonldMainEntityRef struct {
	id   string
	node map[string]json.RawMessage
}

// jsonldCollector walks JSON-LD documents and collects Recipe candidates and
// mainEntity references in document order.
type jsonldCollector struct {
	candidates []jsonldCandidate
	refs       []jsonldMainEntityRef
}

const jsonldMaxDepth = 32

func (c *jsonldCollector) visit(value json.RawMessage, depth int) {
	if depth > jsonldMaxDepth {
		return
	}
	var nodes []json.RawMessage
	if json.Unmarshal(value, &nodes) == nil {
		for _, child := range nodes {
			c.visit(child, depth+1)
		}
		return
	}
	var node map[string]json.RawMessage
	if json.Unmarshal(value, &node) != nil {
		return
	}
	if graph, ok := node["@graph"]; ok {
		c.visit(graph, depth+1)
	}
	if isRecipeType(node) {
		c.candidates = append(c.candidates, jsonldCandidate{node: node, id: nodeID(node)})
	}
	if isPageType(node) {
		c.collectMainEntity(node)
	}
	for _, key := range sortedKeys(node) {
		if key == "@graph" {
			continue
		}
		c.visit(node[key], depth+1)
	}
}

func (c *jsonldCollector) collectMainEntity(node map[string]json.RawMessage) {
	raw, ok := node["mainEntity"]
	if !ok {
		return
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) == nil {
		for _, item := range items {
			c.classifyMainEntity(item)
		}
		return
	}
	c.classifyMainEntity(raw)
}

func (c *jsonldCollector) classifyMainEntity(item json.RawMessage) {
	var node map[string]json.RawMessage
	if json.Unmarshal(item, &node) != nil {
		return
	}
	if isRecipeType(node) {
		c.refs = append(c.refs, jsonldMainEntityRef{node: node})
		return
	}
	if id := nodeID(node); id != "" {
		c.refs = append(c.refs, jsonldMainEntityRef{id: id})
	}
}

// selectJSONLDRecipe chooses the recipe to extract from every JSON-LD block
// of one HTML document. A valid Recipe explicitly identified by a WebPage or
// Article's mainEntity is preferred over unlinked recipes, including recipes
// defined in a later script block. Otherwise the first valid Recipe in
// document order wins. Malformed blocks are skipped so later scripts are
// still considered. Reference resolution is offline: @id references match
// Recipe nodes by exact @id within the collected document.
func selectJSONLDRecipe(blocks []string, ingredientGroups []IngredientGroup) (Recipe, error) {
	if len(blocks) == 0 {
		return Recipe{}, errors.New("no JSON-LD blocks")
	}

	var (
		collector jsonldCollector
		lastErr   error
	)
	for _, raw := range blocks {
		if !json.Valid([]byte(raw)) {
			var node any
			lastErr = fmt.Errorf("unmarshal: %w", json.Unmarshal([]byte(raw), &node))
			continue
		}
		collector.visit(json.RawMessage(raw), 0)
	}

	byID := make(map[string]map[string]json.RawMessage, len(collector.candidates))
	for _, candidate := range collector.candidates {
		if candidate.id != "" {
			if _, ok := byID[candidate.id]; !ok {
				byID[candidate.id] = candidate.node
			}
		}
	}
	for _, ref := range collector.refs {
		node := ref.node
		if node == nil {
			node = byID[ref.id]
		}
		if node == nil {
			continue
		}
		if recipe, err := mapToRecipe(node, ingredientGroups); err == nil {
			return recipe, nil
		}
	}

	for _, candidate := range collector.candidates {
		recipe, err := mapToRecipe(candidate.node, ingredientGroups)
		if err == nil {
			return recipe, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("no Recipe node found")
	}
	return Recipe{}, lastErr
}

func tryParseJSONLD(raw string, ingredientGroups []IngredientGroup) (Recipe, error) {
	if !json.Valid([]byte(raw)) {
		var node any
		err := json.Unmarshal([]byte(raw), &node)
		return Recipe{}, fmt.Errorf("unmarshal: %w", err)
	}
	var collector jsonldCollector
	collector.visit(json.RawMessage(raw), 0)
	var lastErr error
	for _, candidate := range collector.candidates {
		recipe, err := mapToRecipe(candidate.node, ingredientGroups)
		if err == nil {
			return recipe, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return Recipe{}, lastErr
	}
	return Recipe{}, fmt.Errorf("no Recipe node found")
}

func nodeHasType(node map[string]json.RawMessage, want string) bool {
	typeRaw, ok := node["@type"]
	if !ok {
		return false
	}
	var typeStr string
	if err := json.Unmarshal(typeRaw, &typeStr); err == nil {
		return typeStr == want
	}
	var typeArr []string
	if err := json.Unmarshal(typeRaw, &typeArr); err == nil {
		for _, t := range typeArr {
			if t == want {
				return true
			}
		}
	}
	return false
}

func isRecipeType(node map[string]json.RawMessage) bool {
	return nodeHasType(node, "Recipe")
}

func isPageType(node map[string]json.RawMessage) bool {
	return nodeHasType(node, "WebPage") || nodeHasType(node, "Article")
}

func nodeID(node map[string]json.RawMessage) string {
	raw, ok := node["@id"]
	if !ok {
		return ""
	}
	var id string
	if err := json.Unmarshal(raw, &id); err != nil {
		return ""
	}
	return id
}

func sortedKeys(node map[string]json.RawMessage) []string {
	keys := make([]string, 0, len(node))
	for key := range node {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func mapToRecipe(node map[string]json.RawMessage, ingredientGroups []IngredientGroup) (Recipe, error) {
	var recipe Recipe

	if v, ok := node["name"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			recipe.Title = s
		}
	}

	if v, ok := node["recipeIngredient"]; ok {
		var items []string
		if err := json.Unmarshal(v, &items); err == nil && len(items) > 0 {
			recipe.Ingredients = []IngredientGroup{{Group: "", Items: items}}
		}
	}

	if v, ok := node["recipeInstructions"]; ok {
		if steps, err := parseInstructions(v); err == nil {
			recipe.Instructions = steps
		}
	}

	if v, ok := node["recipeYield"]; ok {
		if yield, ok := parseRecipeYield(v); ok {
			recipe.Yield = &yield
		}
	}

	times := map[string]string{}
	for _, f := range []struct{ key, label string }{
		{"prepTime", "Prep Time"},
		{"cookTime", "Cook Time"},
		{"totalTime", "Total Time"},
	} {
		if v, ok := node[f.key]; ok {
			var s string
			if err := json.Unmarshal(v, &s); err == nil && s != "" {
				if parsed := parseDuration(s); parsed != "" {
					times[f.label] = parsed
				}
			}
		}
	}
	if len(times) > 0 {
		recipe.Times = times
	}

	if v, ok := node["description"]; ok {
		var s string
		if err := json.Unmarshal(v, &s); err == nil && s != "" {
			recipe.Notes = &s
		}
	}

	if merged, ok := mergeIngredientGroups(recipe.Ingredients, ingredientGroups); ok {
		recipe.Ingredients = merged
	}

	normalizeRecipe(&recipe)
	if err := validateRecipe(recipe); err != nil {
		return Recipe{}, err
	}
	return recipe, nil
}

func parseRecipeYield(raw json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil && s != "" {
		return s, true
	}

	var values []string
	if err := json.Unmarshal(raw, &values); err == nil {
		for _, value := range values {
			value = strings.TrimSpace(value)
			if value != "" {
				return value, true
			}
		}
	}

	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String(), true
	}

	return "", false
}

func parseInstructions(raw json.RawMessage) ([]string, error) {
	var strSlice []string
	if err := json.Unmarshal(raw, &strSlice); err == nil {
		return strSlice, nil
	}

	var items []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("parse instructions: %w", err)
	}

	var steps []string
	for _, item := range items {
		typeRaw, ok := item["@type"]
		if !ok {
			continue
		}
		var typeStr string
		json.Unmarshal(typeRaw, &typeStr) //nolint:errcheck

		switch typeStr {
		case "HowToStep":
			if textRaw, ok := item["text"]; ok {
				var text string
				if err := json.Unmarshal(textRaw, &text); err == nil && text != "" {
					steps = append(steps, text)
				}
			}
		case "HowToSection":
			if listRaw, ok := item["itemListElement"]; ok {
				var subItems []map[string]json.RawMessage
				if err := json.Unmarshal(listRaw, &subItems); err == nil {
					for _, sub := range subItems {
						if textRaw, ok := sub["text"]; ok {
							var text string
							if err := json.Unmarshal(textRaw, &text); err == nil && text != "" {
								steps = append(steps, text)
							}
						}
					}
				}
			}
		}
	}

	if len(steps) == 0 {
		return nil, fmt.Errorf("no steps found in instruction objects")
	}
	return steps, nil
}

var isoDurationRe = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?)?$`)

func parseDuration(s string) string {
	m := isoDurationRe.FindStringSubmatch(s)
	if m == nil {
		return s
	}
	days, _ := strconv.Atoi(m[1])
	hours, _ := strconv.Atoi(m[2])
	minutes, _ := strconv.Atoi(m[3])

	var parts []string
	switch days {
	case 0:
	case 1:
		parts = append(parts, "1 day")
	default:
		parts = append(parts, fmt.Sprintf("%d days", days))
	}
	switch hours {
	case 0:
	case 1:
		parts = append(parts, "1 hour")
	default:
		parts = append(parts, fmt.Sprintf("%d hours", hours))
	}
	switch minutes {
	case 0:
	case 1:
		parts = append(parts, "1 minute")
	default:
		parts = append(parts, fmt.Sprintf("%d minutes", minutes))
	}

	if len(parts) == 0 {
		return s
	}
	return strings.Join(parts, " ")
}

func mergeIngredientGroups(jsonLDGroups []IngredientGroup, htmlGroups []IngredientGroup) ([]IngredientGroup, bool) {
	if len(jsonLDGroups) != 1 || len(htmlGroups) == 0 {
		return nil, false
	}

	jsonLDItems := jsonLDGroups[0].Items
	if len(jsonLDItems) == 0 || len(jsonLDGroups[0].Group) != 0 {
		return nil, false
	}

	htmlItems := flattenIngredientItems(htmlGroups)
	if len(htmlItems) != len(jsonLDItems) {
		return nil, false
	}

	for i := range jsonLDItems {
		if normalizeIngredientForMatch(jsonLDItems[i]) != normalizeIngredientForMatch(htmlItems[i]) {
			return nil, false
		}
	}

	merged := make([]IngredientGroup, 0, len(htmlGroups))
	offset := 0
	for _, group := range htmlGroups {
		size := len(group.Items)
		if size == 0 {
			continue
		}
		merged = append(merged, IngredientGroup{
			Group: strings.TrimSpace(group.Group),
			Items: append([]string(nil), jsonLDItems[offset:offset+size]...),
		})
		offset += size
	}

	if offset != len(jsonLDItems) || len(merged) == 0 {
		return nil, false
	}
	return merged, true
}

func flattenIngredientItems(groups []IngredientGroup) []string {
	total := 0
	for _, group := range groups {
		total += len(group.Items)
	}

	items := make([]string, 0, total)
	for _, group := range groups {
		items = append(items, group.Items...)
	}
	return items
}

var ingredientNormalizer = strings.NewReplacer(
	"\u00a0", " ",
	"(", " ",
	")", " ",
	",", " ",
	":", " ",
	";", " ",
)

func normalizeIngredientForMatch(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = ingredientNormalizer.Replace(s)
	s = strings.Join(strings.Fields(s), " ")
	return s
}
