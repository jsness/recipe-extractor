package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

func TestWeeklyPlanIntegration(t *testing.T) {
	databaseURL := os.Getenv("RECIPE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("RECIPE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	logger := log.New(io.Discard, "", 0)
	if err := core.Migrate(ctx, pool, logger); err != nil {
		t.Fatal(err)
	}
	app, err := core.New(pool, core.Config{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	makeProfile := func(name string) string {
		t.Helper()
		profile, err := app.CreateProfile(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if _, err := pool.Exec(ctx, `DELETE FROM recipes WHERE profile_id = $1`, profile.ID); err != nil {
				t.Error(err)
			}
			if _, err := pool.Exec(ctx, `DELETE FROM profiles WHERE id = $1`, profile.ID); err != nil {
				t.Error(err)
			}
		})
		return profile.ID
	}
	owner, other := makeProfile("Weekly plan test"), makeProfile("Other weekly plan test")
	yield := "4 servings"
	recipe, err := app.Store().UpsertRecipe(ctx, owner, store.RecipeInput{
		Title: "Soup", SourceURL: "https://example.com/" + owner, Yield: &yield,
		Ingredients:  []store.IngredientGroup{{Items: []string{"1onion", "1 - onion"}}},
		Instructions: []string{"Cook"},
	})
	if err != nil {
		t.Fatal(err)
	}
	routes := NewHandler(Config{}, app, logger).Routes()
	const week = "/api/v1/weekly-plans/2026-12-14"
	request := func(profile, method, path string, body any, expected int) weeklyPlanResponse {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, path, bytes.NewReader(raw))
		req.Header.Set("X-Profile-Id", profile)
		resp := httptest.NewRecorder()
		routes.ServeHTTP(resp, req)
		if resp.Code != expected {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, resp.Code, expected, resp.Body.String())
		}
		var plan weeklyPlanResponse
		if expected == http.StatusOK {
			if err := json.Unmarshal(resp.Body.Bytes(), &plan); err != nil {
				t.Fatal(err)
			}
		}
		return plan
	}
	menu := weeklyMenuRequest{Meals: []core.WeeklyMealInput{{RecipeID: recipe}}}
	request(other, http.MethodPut, week, menu, http.StatusNotFound)
	saved := request(owner, http.MethodPut, week, menu, http.StatusOK)
	if len(saved.Groceries) != 1 || saved.Groceries[0].Min != 2 || saved.Revision != 1 || saved.DefaultServings != 0 {
		t.Fatalf("invalid grocery list: %+v", saved)
	}
	request(owner, http.MethodPut, week, menu, http.StatusConflict)
	edit := groceryEditRequest{Revision: saved.Revision, Action: "status", ID: saved.Groceries[0].ID, Value: "pantry"}
	request(other, http.MethodPatch, week+"/groceries", edit, http.StatusConflict)
	edit.Revision = 0
	request(other, http.MethodPatch, week+"/groceries", edit, http.StatusBadRequest)
	edit.Revision = saved.Revision
	covered := request(owner, http.MethodPatch, week+"/groceries", edit, http.StatusOK)

	if _, err := app.DeleteRecipe(ctx, owner, recipe); err != nil {
		t.Fatal(err)
	}
	menu.Revision = covered.Revision
	menu.Meals[0].ID = saved.Meals[0].ID
	menu.Meals[0].Servings = 6
	request(owner, http.MethodPut, week, menu, http.StatusOK)
	reloaded := request(owner, http.MethodGet, week, nil, http.StatusOK)
	if len(reloaded.Groceries) != 1 || len(reloaded.Meals) != 1 ||
		reloaded.Groceries[0].Min != 3 || !reloaded.Groceries[0].Recheck || reloaded.Groceries[0].Status != "needed" {
		t.Fatalf("expected snapshot to survive deletion and reopen pantry item: %+v", reloaded)
	}
	if empty := request(other, http.MethodGet, week, nil, http.StatusOK); empty.Revision != 0 || len(empty.Meals) != 0 {
		t.Fatalf("other profile saw saved week: %+v", empty)
	}

	sourceRecipe, err := app.Store().UpsertRecipe(ctx, owner, store.RecipeInput{
		Title: "Barbacoa", Yield: &yield, SourceURL: "https://example.com/" + owner + "/barbacoa",
		Ingredients:  []store.IngredientGroup{{Items: []string{"3-4 cups beef broth", "1/2 cup beef broth or beer or water"}}},
		Instructions: []string{"Cook"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const choiceWeek = "/api/v1/weekly-plans/2026-12-21"
	initial := request(owner, http.MethodPut, choiceWeek, weeklyMenuRequest{
		Meals: []core.WeeklyMealInput{{RecipeID: sourceRecipe}},
	}, http.StatusOK)
	if len(initial.Groceries) != 2 || initial.Groceries[1].Kind != "choice" ||
		len(initial.Groceries[1].Sources[0].Options) != 3 {
		t.Fatalf("expected one grocery and one choice: %+v", initial.Groceries)
	}
	choiceID := initial.Groceries[1].Sources[0].ID
	path := choiceWeek + "/groceries"
	covered = request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: initial.Revision, Action: "status", ID: initial.Groceries[0].ID, Value: "pantry",
	}, http.StatusOK)
	refreshed := request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: covered.Revision, Action: "refresh",
	}, http.StatusOK)
	if refreshed.Groceries[0].Status != "pantry" {
		t.Fatal("refresh lost a pantry check")
	}
	chosen := request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: refreshed.Revision, Action: "choose", ID: choiceID, Value: "beef broth",
	}, http.StatusOK)
	reloaded = request(owner, http.MethodGet, choiceWeek, nil, http.StatusOK)
	if reloaded.Revision != chosen.Revision || len(reloaded.Groceries) != 1 ||
		reloaded.Groceries[0].Min != 3.5 || reloaded.Groceries[0].Max != 4.5 ||
		!reloaded.Groceries[0].Recheck || reloaded.Groceries[0].Sources[1].Choice != "beef broth" {
		t.Fatalf("choice should persist, expand the range, and reopen the pantry check: %+v", reloaded)
	}
	request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: chosen.Revision, Action: "choose", ID: choiceID, Value: "milk",
	}, http.StatusBadRequest)
	cleared := request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: chosen.Revision, Action: "choose", ID: choiceID,
	}, http.StatusOK)
	if len(cleared.Groceries) != 2 || cleared.Groceries[0].Min != 3 || cleared.Groceries[1].Kind != "choice" {
		t.Fatalf("clearing the choice should restore both rows: %+v", cleared.Groceries)
	}

	pantryEdit := groceryEditRequest{
		Revision: cleared.Revision, Action: "pantry_amount", ID: cleared.Groceries[0].ID, Value: "2 1/2",
	}
	withPantry := request(owner, http.MethodPatch, path, pantryEdit, http.StatusOK)
	gotBroth := withPantry.Groceries[0]
	if gotBroth.Min != 3 || gotBroth.Max != 4 || gotBroth.OnHand != 2.5 ||
		gotBroth.RemainingMin != .5 || gotBroth.RemainingMax != 1.5 || gotBroth.Status != "needed" {
		t.Fatalf("pantry amount should reduce both ends of the shopping range: %+v", gotBroth)
	}
	request(owner, http.MethodPatch, path, pantryEdit, http.StatusConflict)
	gotBroth = request(owner, http.MethodGet, choiceWeek, nil, http.StatusOK).Groceries[0]
	if gotBroth.OnHand != 2.5 || gotBroth.RemainingMax != 1.5 {
		t.Fatalf("pantry amount did not survive reload: %+v", gotBroth)
	}
	pantryEdit.Revision = withPantry.Revision
	pantryEdit.ID = cleared.Groceries[1].ID
	request(owner, http.MethodPatch, path, pantryEdit, http.StatusBadRequest)

	purchasedBroth := request(owner, http.MethodPatch, path, groceryEditRequest{
		Revision: withPantry.Revision, Action: "purchase_amount", ID: gotBroth.ID, Value: "1 1/2",
	}, http.StatusOK)
	if item := purchasedBroth.Groceries[0]; item.Status != "purchased" || item.Purchased != 1.5 || item.RemainingMax != 0 {
		t.Fatalf("recorded purchase did not cover the prior amount: %+v", item)
	}
	request(owner, http.MethodPut, choiceWeek, weeklyMenuRequest{
		Revision: purchasedBroth.Revision,
		Meals:    []core.WeeklyMealInput{{ID: cleared.Meals[0].ID, Servings: 8}},
	}, http.StatusOK)
	gotBroth = request(owner, http.MethodGet, choiceWeek, nil, http.StatusOK).Groceries[0]
	if gotBroth.Status != "needed" || gotBroth.Purchased != 1.5 ||
		gotBroth.RemainingMin != 2 || gotBroth.RemainingMax != 4 || !gotBroth.Recheck {
		t.Fatalf("serving changes should only ask for additional broth: %+v", gotBroth)
	}

	const packagedLine = "2 (14-oz) cans diced tomatoes, drained"
	packagedRecipe, err := app.Store().UpsertRecipe(ctx, owner, store.RecipeInput{
		Title: "Tomato soup", Yield: &yield, SourceURL: "https://example.com/" + owner + "/tomato-soup",
		Ingredients:  []store.IngredientGroup{{Items: []string{packagedLine}}},
		Instructions: []string{"Cook"},
	})
	if err != nil {
		t.Fatal(err)
	}
	suggest := func(profileID, week, id string, revision, expected int) (result struct {
		Correction string `json:"correction"`
		Saved      bool   `json:"saved"`
	}) {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"id": id, "revision": revision})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, week+"/groceries/suggestion", bytes.NewReader(raw))
		req.Header.Set("X-Profile-Id", profileID)
		res := httptest.NewRecorder()
		routes.ServeHTTP(res, req)
		if res.Code != expected {
			t.Fatalf("suggestion status %d, want %d: %s", res.Code, expected, res.Body)
		}
		if expected == http.StatusOK {
			if err := json.Unmarshal(res.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	const firstWeek = "/api/v1/weekly-plans/2027-01-04"
	const nextWeek = "/api/v1/weekly-plans/2027-01-11"
	packagedMenu := weeklyMenuRequest{Meals: []core.WeeklyMealInput{{RecipeID: packagedRecipe}}}
	first := request(owner, http.MethodPut, firstWeek, packagedMenu, http.StatusOK)
	if len(first.Groceries) != 1 || !first.Groceries[0].Review {
		t.Fatalf("source should require review: %+v", first.Groceries)
	}
	id := first.Groceries[0].Sources[0].ID
	suggest(owner, firstWeek, id, first.Revision, http.StatusServiceUnavailable)
	suggest(other, firstWeek, id, 0, http.StatusBadRequest)
	suggest(owner, firstWeek, id, 0, http.StatusConflict)

	const confirmedLine = "2 cans (14 oz each) diced tomatoes"
	confirmed := request(owner, http.MethodPatch, firstWeek+"/groceries", groceryEditRequest{
		Revision: first.Revision, ID: id, Action: "confirm_suggestion", Value: confirmedLine,
	}, http.StatusOK)
	if len(confirmed.Groceries) != 1 || confirmed.Groceries[0].PackageSize != "14 oz" ||
		confirmed.Groceries[0].Min != 2 || confirmed.Groceries[0].Review {
		t.Fatalf("confirmation did not update the list: %+v", confirmed.Groceries)
	}

	next := request(owner, http.MethodPut, nextWeek, packagedMenu, http.StatusOK)
	nextID := next.Groceries[0].Sources[0].ID
	if cached := suggest(owner, nextWeek, nextID, next.Revision, http.StatusOK); !cached.Saved || cached.Correction != confirmedLine {
		t.Fatalf("the approved interpretation should be reused as a suggestion: %+v", cached)
	}
	unchanged := request(owner, http.MethodGet, nextWeek, nil, http.StatusOK)
	if unchanged.Revision != next.Revision || !unchanged.Groceries[0].Review {
		t.Fatalf("requesting a suggestion mutated the new list: %+v", unchanged)
	}
}
