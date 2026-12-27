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
	if len(saved.Meals) != 1 || saved.Meals[0].Original != 4 || saved.Revision != 1 || saved.DefaultServings != 0 {
		t.Fatalf("invalid menu: %+v", saved)
	}
	request(owner, http.MethodPut, week, menu, http.StatusConflict)
	if len(request(other, http.MethodGet, week, nil, http.StatusOK).Meals) != 0 {
		t.Fatal("menu visible to another profile")
	}
	// Previously saved weeks can contain extra grocery data.
	if _, err := pool.Exec(ctx, `UPDATE weekly_plans SET contents = contents || '{"Groceries":[{"Name":"onion"}]}'::jsonb WHERE profile_id = $1`, owner); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DeleteRecipe(ctx, owner, recipe); err != nil {
		t.Fatal(err)
	}
	day := 0
	menu.Revision = saved.Revision
	menu.DefaultServings = 6
	menu.Meals[0].ID = saved.Meals[0].ID
	menu.Meals[0].Day = &day
	menu.Meals[0].Servings = 8
	request(owner, http.MethodPut, week, menu, http.StatusOK)
	updated := request(owner, http.MethodGet, week, nil, http.StatusOK)
	if updated.DefaultServings != 6 || len(updated.Meals) != 1 {
		t.Fatalf("invalid updated week: %+v", updated)
	}
	meal := updated.Meals[0]
	if meal.Day == nil || *meal.Day != day || meal.Servings != 8 || len(meal.Ingredients) != 1 ||
		len(meal.Ingredients[0].Items) != 2 || meal.Ingredients[0].Items[0] != "1onion" {
		t.Fatalf("lost snapshot or overrides: %+v", meal)
	}
	menu.Revision = updated.Revision
	menu.Meals = append(menu.Meals, menu.Meals[0])
	request(owner, http.MethodPut, week, menu, http.StatusBadRequest)
}
