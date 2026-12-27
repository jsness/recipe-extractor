package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jsness/recipe-extractor/server/store"
)

func TestRecipeSearchIntegration(t *testing.T) {
	app, profile, other, routes := recipeLibrary(t)
	ctx := context.Background()
	save := func(owner, title string, lines ...string) string {
		t.Helper()
		id, err := app.Store().UpsertRecipe(ctx, owner, store.RecipeInput{
			Title: title, SourceURL: "https://example.com/" + title,
			Ingredients: []store.IngredientGroup{{Group: "Garlic", Items: lines}}, Instructions: []string{},
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	save(other.ID, "Beef Stew", "chuck roast")
	stew := save(profile.ID, "Guinness Beef Stew", "3 lbs beef chuck", "2 carrots")
	tacos := save(profile.ID, "Barbacoa Tacos", "2 lbs chuck roast", "1 onion")
	soup := save(profile.ID, "Soup", "beef broth", "stew vegetables")
	note := "Try beef stew next time"
	if err := app.Store().UpdateRecipeReminder(ctx, profile.ID, soup, &note); err != nil {
		t.Fatal(err)
	}
	search := func(query string, total int, want ...string) searchResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/recipes/search?"+query, nil)
		req.Header.Set("X-Profile-Id", profile.ID)
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		var page searchResponse
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &page) != nil || page.Results == nil {
			t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
		}
		var got []string
		for _, hit := range page.Results {
			got = append(got, hit.ID)
		}
		if page.Total != total || !slices.Equal(got, want) {
			t.Fatalf("%s: got %+v, want %d %v", query, page, total, want)
		}
		return page
	}
	page := search("q=BEEF+stew", 2, stew, soup)
	if !page.Results[1].MatchedReminder {
		t.Fatal("missing reminder reason")
	}
	search("q=stew+beef", 1, stew)
	search("q=guin", 1, stew)
	page = search("q=chuck+roast&sort=title-asc", 2, tacos, stew)
	if !slices.Equal(page.Results[1].MatchedIngredients, []string{"3 lbs beef chuck"}) {
		t.Fatal(page)
	}
	search("include=beef+chuck&include=carrot", 1, stew)
	search("include=carrot&include=onion&match=any&sort=title-desc", 2, stew, tacos)
	search("exclude=chuck+roast", 1, soup)
	search("include=garlic", 0)
	search("include=beef+stew", 0)
	search("reminder=NEXT&has_reminder=true", 1, soup)
	search("has_reminder=false&limit=1&offset=1&sort=title-asc", 2, stew)
	search("limit=1&offset=10", 3)
	search("q=%25", 0)
	search("sort=extracted-asc", 3, stew, tacos, soup)
}

func TestInvalidRecipeSearch(t *testing.T) {
	routes := NewHandler(Config{}, nil, nil).Routes()
	for _, query := range []string{"", "limit=0", "limit=101", "offset=-1", "offset=a", "match=no", "sort=unknown", "has_reminder=yes", "include=", "q=" + strings.Repeat("a", 151), strings.Repeat("exclude=x&", 21)} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/recipes/search?"+query, nil)
		if query != "" {
			req.Header.Set("X-Profile-Id", "profile")
		}
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != 400 {
			t.Errorf("%q: %d", query, rec.Code)
		}
	}
}
