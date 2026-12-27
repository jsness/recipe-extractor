package api

import (
	"time"

	"github.com/jsness/recipe-extractor/server/scraper"
	"github.com/jsness/recipe-extractor/server/store"
)

type createRecipeRequest struct {
	URL string `json:"url"`
}

type createProfileRequest struct {
	Name string `json:"name"`
}

type createRecipeResponse struct {
	ExtractionID string `json:"extraction_id"`
	Status       string `json:"status"`
}

type profileResponse struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
}

type recipeSummaryResponse struct {
	ID               string    `json:"id"`
	Title            string    `json:"title"`
	CreatedAt        time.Time `json:"created_at"`
	OriginalServings int       `json:"original_servings,omitempty"`
	Reminder         *string   `json:"reminder,omitempty"`
}

type relatedRecipeResponse struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Relationship string `json:"relationship"` // "component" | "used_in"
}

type recipeResponse struct {
	ID             string                  `json:"id"`
	Title          string                  `json:"title"`
	Ingredients    []store.IngredientGroup `json:"ingredients"`
	Instructions   []string                `json:"instructions"`
	Yield          *string                 `json:"yield,omitempty"`
	Times          map[string]string       `json:"times,omitempty"`
	Notes          *string                 `json:"notes,omitempty"`
	Reminder       *string                 `json:"reminder,omitempty"`
	SourceURL      string                  `json:"source_url"`
	CreatedAt      time.Time               `json:"created_at"`
	RelatedRecipes []relatedRecipeResponse `json:"related_recipes,omitempty"`
}

type getRecipeExtractionResponse struct {
	ID                   string  `json:"id"`
	SourceURL            string  `json:"source_url"`
	Status               string  `json:"status"`
	RecipeID             *string `json:"recipe_id,omitempty"`
	ErrorMessage         *string `json:"error_message,omitempty"`
	CanTryArchivedSource bool    `json:"can_try_archived_source,omitempty"`
}

type archivedSnapshotResponse struct {
	ArchivedURL string `json:"archived_url"`
	Timestamp   string `json:"timestamp"`
}

func newRecipeResponse(recipe store.Recipe, related []store.RelatedRecipe) recipeResponse {
	resp := recipeResponse{
		ID:           recipe.ID,
		Title:        recipe.Title,
		Ingredients:  recipe.Ingredients,
		Instructions: recipe.Instructions,
		Yield:        recipe.Yield,
		Times:        recipe.Times,
		Notes:        recipe.Notes,
		Reminder:     recipe.Reminder,
		SourceURL:    recipe.SourceURL,
		CreatedAt:    recipe.CreatedAt,
	}
	for _, rel := range related {
		resp.RelatedRecipes = append(resp.RelatedRecipes, relatedRecipeResponse{
			ID:           rel.ID,
			Title:        rel.Title,
			Relationship: rel.Relationship,
		})
	}
	return resp
}

func newRecipeExtractionResponse(extraction store.RecipeExtraction) getRecipeExtractionResponse {
	canTryArchivedSource := extraction.Status == "failed" &&
		extraction.ErrorMessage != nil &&
		scraper.SupportsArchivedFallback(*extraction.ErrorMessage) &&
		!scraper.IsArchivedURL(extraction.SourceURL)

	return getRecipeExtractionResponse{
		ID:                   extraction.ID,
		SourceURL:            extraction.SourceURL,
		Status:               extraction.Status,
		RecipeID:             extraction.RecipeID,
		ErrorMessage:         extraction.ErrorMessage,
		CanTryArchivedSource: canTryArchivedSource,
	}
}

func newProfileResponse(profile store.Profile) profileResponse {
	return profileResponse{
		ID:        profile.ID,
		Name:      profile.Name,
		CreatedAt: profile.CreatedAt,
	}
}
