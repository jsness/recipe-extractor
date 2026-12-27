package core

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jsness/recipe-extractor/server/store"
)

var ErrInvalidSearch = errors.New("invalid recipe search")

type RecipeSearch struct {
	Query, Reminder  string
	Include, Exclude []string
	Match, Sort      string
	HasReminder      *bool
	Limit, Offset    int
}

// Expand only complete ingredient names. Never rewrite the saved recipe.
var ingredientAliases = [][]string{
	{"chuck roast", "beef chuck"},
	{"scallion", "green onion", "spring onion"},
	{"cilantro", "coriander leaves"},
	{"bell pepper", "capsicum"},
	{"zucchini", "courgette"},
	{"eggplant", "aubergine"},
	{"ground beef", "beef mince", "minced beef"},
	{"garbanzo bean", "chickpea"},
}

func ingredientVariants(term string) []string {
	name := strings.ToLower(term)
	for _, group := range ingredientAliases {
		for _, alias := range group {
			if name == alias || name == alias+"s" {
				return group
			}
		}
	}
	return []string{term}
}

func (a *App) SearchRecipes(ctx context.Context, profileID string, in RecipeSearch) (store.SearchPage, error) {
	invalid := store.SearchPage{}
	if in.Limit == 0 {
		in.Limit = 20
	}
	if in.Limit < 1 || in.Limit > 100 || in.Offset < 0 || len(in.Include)+len(in.Exclude) > 20 {
		return invalid, ErrInvalidSearch
	}
	if in.Match != "" && in.Match != "all" && in.Match != "any" {
		return invalid, ErrInvalidSearch
	}
	switch in.Sort {
	case "", "relevance", "title-asc", "title-desc", "extracted-asc", "extracted-desc":
	default:
		return invalid, ErrInvalidSearch
	}
	opts := store.SearchOptions{
		Limit: in.Limit, Offset: in.Offset, Sort: in.Sort, Any: in.Match == "any",
		HasReminder: in.HasReminder, Reminder: strings.TrimSpace(in.Reminder),
		Query: strings.Join(strings.Fields(in.Query), " "),
	}
	valid := func(term string) bool {
		return utf8.ValidString(term) && utf8.RuneCountInString(term) <= 150 && !strings.ContainsRune(term, 0)
	}
	if !valid(opts.Query) || !valid(opts.Reminder) {
		return invalid, ErrInvalidSearch
	}
	add := func(kind, term string) {
		for _, variant := range ingredientVariants(term) {
			opts.Terms = append(opts.Terms, store.SearchTerm{Kind: kind, Term: term, Variant: variant})
		}
	}
	if opts.Query != "" {
		add("query", opts.Query)
	}
	for kind, values := range map[string][]string{"include": in.Include, "exclude": in.Exclude} {
		for _, raw := range values {
			term := strings.Join(strings.Fields(raw), " ")
			if term == "" || !valid(term) {
				return invalid, ErrInvalidSearch
			}
			add(kind, term)
		}
	}
	return a.store.SearchRecipes(ctx, profileID, opts)
}
