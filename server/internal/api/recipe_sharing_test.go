package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

func TestRecipeSharingIntegration(t *testing.T) {
	databaseURL := os.Getenv("RECIPE_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("RECIPE_TEST_DATABASE_URL is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	logger := log.New(io.Discard, "", 0)
	if err := core.Migrate(ctx, pool, logger); err != nil {
		t.Fatal(err)
	}
	app, err := core.New(pool, core.Config{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	newProfile := func(name string) string {
		t.Helper()
		profile, err := app.CreateProfile(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return profile.ID
	}
	profile, other := newProfile("Sharing test"), newProfile("Second sharing profile")
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM recipes WHERE profile_id IN ($1, $2)`, profile, other)
		_, _ = pool.Exec(ctx, `DELETE FROM profiles WHERE id IN ($1, $2)`, profile, other)
	}()

	input := store.RecipeInput{
		Title: "Soup", SourceURL: "https://example.com/soup",
		Ingredients: []store.IngredientGroup{{Items: []string{"Salt"}}}, Instructions: []string{"Simmer"},
		LinkedRecipeURLs: []string{"https://example.com/stock"},
	}
	save := func(profileID string) string {
		t.Helper()
		id, err := app.Store().UpsertRecipe(ctx, profileID, input)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	id, otherID := save(profile), save(other)
	var guid string
	if err := pool.QueryRow(ctx, `SELECT share_id::text FROM recipes WHERE id = $1`, id).Scan(&guid); err != nil {
		t.Fatal(err)
	}
	if !validUUID(guid) || guid == id {
		t.Fatal("expected a separate sharing UUID at recipe creation")
	}

	const origin = "https://recipes.example.com"
	routes := NewHandler(Config{PublicBaseURL: origin + "/"}, app, logger).Routes()
	request := func(method, path, profileID string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, nil)
		if profileID != "" {
			req.Header.Set("X-Profile-Id", profileID)
		}
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s %s returned %d, want %d: %s", method, path, rec.Code, status, rec.Body)
		}
		return rec
	}
	readLink := func(method, recipeID, profileID string) string {
		t.Helper()
		rec := request(method, "/api/v1/recipes/"+recipeID+"/share", profileID, http.StatusOK)
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("sharing settings can be cached")
		}
		var share recipeShareResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &share); err != nil {
			t.Fatal(err)
		}
		if share.URL == nil {
			return ""
		}
		if !strings.HasPrefix(*share.URL, origin+"/recipe/") {
			t.Fatalf("unexpected public link %q", *share.URL)
		}
		return strings.TrimPrefix(*share.URL, origin+"/recipe/")
	}
	publicPath := "/api/public/recipes/"
	managePath := "/api/v1/recipes/" + id + "/share"
	request(http.MethodGet, publicPath+"invalid", "", http.StatusNotFound)
	request(http.MethodGet, publicPath+id, "", http.StatusNotFound)
	request(http.MethodGet, publicPath+guid, "", http.StatusNotFound)
	request(http.MethodGet, managePath, "", http.StatusBadRequest)
	request(http.MethodGet, managePath, other, http.StatusNotFound)
	request(http.MethodPut, managePath, other, http.StatusNotFound)
	if readLink(http.MethodGet, id, profile) != "" || readLink(http.MethodPut, id, profile) != guid {
		t.Fatal("sharing should start off and first use should activate the assigned UUID")
	}
	if readLink(http.MethodPut, id, profile) != guid || readLink(http.MethodPut, otherID, other) == guid {
		t.Fatal("enabling sharing should preserve the active link and separate profiles")
	}
	request(http.MethodPatch, publicPath+guid, "", http.StatusMethodNotAllowed)
	request(http.MethodDelete, publicPath+guid, "", http.StatusMethodNotAllowed)
	request(http.MethodPost, publicPath+guid, "", http.StatusMethodNotAllowed)

	if _, err := app.UpdateRecipeReminder(ctx, profile, id, "Taste before salting."); err != nil {
		t.Fatal(err)
	}
	input.Title = "Updated soup"
	if save(profile) != id || readLink(http.MethodGet, id, profile) != guid {
		t.Fatal("upsert changed the recipe ID or share link")
	}
	rec := request(http.MethodGet, publicPath+guid, "", http.StatusOK)
	if rec.Header().Get("Cache-Control") != "no-store" ||
		rec.Header().Get("Referrer-Policy") != "no-referrer" ||
		rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
		t.Fatal("shared recipe is missing privacy headers")
	}
	var content map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &content); err != nil {
		t.Fatal(err)
	}
	if content["title"] != "Updated soup" || content["reminder"] != "Taste before salting." {
		t.Fatalf("shared recipe did not reflect live updates: %v", content)
	}
	for key := range content {
		switch key {
		case "title", "ingredients", "instructions", "yield", "times", "notes", "reminder", "source_url":
		default:
			t.Fatalf("public response included private field %q", key)
		}
	}

	rotated := readLink(http.MethodPost, id, profile)
	if rotated == "" || rotated == guid {
		t.Fatal("rotation did not issue a new link")
	}
	request(http.MethodGet, publicPath+guid, "", http.StatusNotFound)
	request(http.MethodGet, publicPath+rotated, "", http.StatusOK)
	if readLink(http.MethodDelete, id, profile) != "" {
		t.Fatal("stopping sharing should remove the link")
	}
	request(http.MethodGet, publicPath+rotated, "", http.StatusNotFound)
	reopened := readLink(http.MethodPut, id, profile)
	if reopened == "" || reopened == rotated || reopened == guid {
		t.Fatal("enabling sharing restored a revoked link")
	}
	request(http.MethodDelete, "/api/v1/recipes/"+id, profile, http.StatusNoContent)
	request(http.MethodGet, publicPath+reopened, "", http.StatusNotFound)
}
