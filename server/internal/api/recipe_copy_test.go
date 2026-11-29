package api

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jsness/recipe-extractor/server/core"
	"github.com/jsness/recipe-extractor/server/store"
)

func TestCopyRecipeToProfileIntegration(t *testing.T) {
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
	makeProfile := func(name string) string {
		t.Helper()
		profile, err := app.CreateProfile(ctx, name)
		if err != nil {
			t.Fatal(err)
		}
		return profile.ID
	}
	source := makeProfile("Copy source")
	destination := makeProfile("Copy destination")
	other := makeProfile("Another copy destination")
	defer func() {
		_, _ = pool.Exec(ctx, `DELETE FROM recipes WHERE profile_id IN ($1, $2, $3)`, source, destination, other)
		_, _ = pool.Exec(ctx, `DELETE FROM profiles WHERE id IN ($1, $2, $3)`, source, destination, other)
	}()

	yield, notes := "4 servings", "Use a wide pan."
	input := store.RecipeInput{
		Title: "Soup", SourceURL: "https://example.com/copy-test", Yield: &yield, Notes: &notes,
		Ingredients:  []store.IngredientGroup{{Group: "Soup", Items: []string{"Salt"}}},
		Instructions: []string{"Simmer"}, Times: map[string]string{"cook": "20 minutes"},
		LinkedRecipeURLs: []string{"https://example.com/stock"},
	}
	id, err := app.Store().UpsertRecipe(ctx, source, input)
	if err != nil {
		t.Fatal(err)
	}
	subrecipeID, err := app.Store().UpsertRecipe(ctx, source, store.RecipeInput{
		Title: "Stock", SourceURL: input.LinkedRecipeURLs[0],
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Store().CreateRecipeRelationship(ctx, source, id, subrecipeID); err != nil {
		t.Fatal(err)
	}
	originalReminder := "Taste before salting."
	original, err := app.UpdateRecipeReminder(ctx, source, id, originalReminder)
	if err != nil {
		t.Fatal(err)
	}
	originalShare, err := app.SetRecipeShare(ctx, source, id, true, false)
	if err != nil || originalShare == nil {
		t.Fatalf("enable source sharing: %v", err)
	}

	routes := NewHandler(Config{}, app, logger).Routes()
	copyPath := "/api/v1/recipes/" + id + "/copy"
	request := func(path, profileID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if profileID != "" {
			req.Header.Set("X-Profile-Id", profileID)
		}
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		return rec
	}
	checkStatus := func(rec *httptest.ResponseRecorder, want int) {
		t.Helper()
		if rec.Code != want {
			t.Fatalf("copy status %d, want %d: %s", rec.Code, want, rec.Body)
		}
	}
	copyID := func(rec *httptest.ResponseRecorder) string {
		t.Helper()
		checkStatus(rec, http.StatusCreated)
		var result struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || !validUUID(result.ID) || result.ID == id {
			t.Fatalf("copy did not return a fresh recipe ID: %s", rec.Body)
		}
		return result.ID
	}
	toDestination := `{"destination_profile_id":"` + destination + `"}`
	toOtherDestination := `{"destination_profile_id":"` + other + `"}`
	checkStatus(request(copyPath, "", toDestination), http.StatusBadRequest)
	checkStatus(request(copyPath, source, toDestination+`{}`), http.StatusBadRequest)
	checkStatus(request(copyPath, source, `{"destination_profile_id":"invalid"}`), http.StatusBadRequest)
	checkStatus(request(copyPath, source, `{"destination_profile_id":"`+strings.ToUpper(source)+`"}`), http.StatusBadRequest)
	checkStatus(request(copyPath, other, toDestination), http.StatusNotFound)
	checkStatus(request(copyPath, source, `{"destination_profile_id":"00000000-0000-4000-8000-000000000000"}`), http.StatusNotFound)
	checkStatus(request("/api/public/recipes/"+*originalShare+"/copy", "", toDestination), http.StatusNotFound)

	firstCopyID := copyID(request(copyPath, source, toDestination))
	firstCopy, err := app.GetRecipe(ctx, destination, firstCopyID)
	if err != nil {
		t.Fatal(err)
	}
	wantContent := original.Recipe
	wantContent.ID = firstCopyID
	wantContent.CreatedAt = firstCopy.Recipe.CreatedAt
	wantContent.LinkedRecipeURLs = []string{}
	if !reflect.DeepEqual(firstCopy.Recipe, wantContent) || len(firstCopy.RelatedRecipes) != 0 {
		t.Fatalf("unexpected copied recipe: %+v", firstCopy)
	}
	if share, err := app.GetRecipeShare(ctx, destination, firstCopyID); err != nil || share != nil {
		t.Fatalf("public sharing should start off: %v, %v", share, err)
	}
	var shareID string
	if err := pool.QueryRow(ctx, `SELECT share_id::text FROM recipes WHERE id = $1`, firstCopyID).Scan(&shareID); err != nil ||
		!validUUID(shareID) || shareID == *originalShare {
		t.Fatalf("copy did not get a separate share UUID: %s, %v", shareID, err)
	}
	if _, err := app.GetRecipe(ctx, source, firstCopyID); !core.IsNotFound(err) {
		t.Fatalf("copy appeared under the source profile: %v", err)
	}
	if extraction, err := app.Store().GetRecipeExtractionBySourceURL(ctx, destination, input.SourceURL); err != nil || extraction != nil {
		t.Fatalf("copy created an extraction: %v, %v", extraction, err)
	}

	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() { results <- request(copyPath, source, toOtherDestination) }()
	}
	first, second := <-results, <-results
	if first.Code != http.StatusCreated {
		first, second = second, first
	}
	secondCopyID := copyID(first)
	checkStatus(second, http.StatusConflict)
	secondCopy, err := app.GetRecipe(ctx, other, secondCopyID)
	if err != nil || secondCopy.Recipe.Reminder == nil || *secondCopy.Recipe.Reminder != originalReminder {
		t.Fatalf("reminder was not copied: %+v, %v", secondCopy, err)
	}

	ownReminder := "Try it with pepper."
	if _, err := app.UpdateRecipeReminder(ctx, destination, firstCopyID, ownReminder); err != nil {
		t.Fatal(err)
	}
	input.Title = "Updated soup"
	if _, err := app.Store().UpsertRecipe(ctx, source, input); err != nil {
		t.Fatal(err)
	}
	checkStatus(request(copyPath, source, toDestination), http.StatusConflict)
	preserved, err := app.GetRecipe(ctx, destination, firstCopyID)
	if err != nil || preserved.Recipe.Title != original.Recipe.Title ||
		preserved.Recipe.Reminder == nil || *preserved.Recipe.Reminder != ownReminder {
		t.Fatalf("duplicate copy overwrote an existing recipe: %+v, %v", preserved, err)
	}
	updatedCopy, err := app.UpdateRecipeReminder(ctx, other, secondCopyID, "")
	if err != nil || updatedCopy.Recipe.Reminder != nil {
		t.Fatalf("remove copied reminder: %+v, %v", updatedCopy, err)
	}
	if deleted, err := app.DeleteRecipe(ctx, destination, firstCopyID); err != nil || !deleted {
		t.Fatalf("delete destination: %v, %v", deleted, err)
	}
	stillOriginal, err := app.GetSharedRecipe(ctx, *originalShare)
	if err != nil || stillOriginal.Reminder == nil || *stillOriginal.Reminder != originalReminder {
		t.Fatalf("destination changes affected the original: %+v, %v", stillOriginal, err)
	}
	if deleted, err := app.DeleteRecipe(ctx, source, id); err != nil || !deleted {
		t.Fatalf("delete source: %v, %v", deleted, err)
	}
	if _, err := app.GetRecipe(ctx, other, secondCopyID); err != nil {
		t.Fatalf("deleting the source broke the other copy: %v", err)
	}
}
