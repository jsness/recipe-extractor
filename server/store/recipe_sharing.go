package store

import (
	"context"
	"database/sql"
)

func (s *Store) GetSharedRecipe(ctx context.Context, shareID string) (Recipe, error) {
	const q = `
		SELECT id::text, title, ingredients, instructions, yield, times, notes, source_url, linked_recipe_urls, created_at, reminder
		FROM recipes
		WHERE share_id = $1 AND share_enabled
	`
	return scanRecipe(s.Pool.QueryRow(ctx, q, shareID))
}

func (s *Store) GetRecipeShare(ctx context.Context, profileID, recipeID string) (*string, error) {
	const q = `
		SELECT CASE WHEN share_enabled THEN share_id::text END
		FROM recipes WHERE id = $1 AND profile_id = $2
	`
	var shareID sql.NullString
	err := s.Pool.QueryRow(ctx, q, recipeID, profileID).Scan(&shareID)
	return nullableStringPtr(shareID), err
}

func (s *Store) SetRecipeShare(ctx context.Context, profileID, recipeID string, enabled, rotate bool) (*string, error) {
	// Rotate on revocation so enabling sharing later never restores a revoked link.
	const q = `
		UPDATE recipes
		SET share_id = CASE WHEN $4 OR (share_enabled AND NOT $3) THEN gen_random_uuid() ELSE share_id END,
		    share_enabled = $3
		WHERE id = $1 AND profile_id = $2
		RETURNING CASE WHEN share_enabled THEN share_id::text END
	`
	var shareID sql.NullString
	err := s.Pool.QueryRow(ctx, q, recipeID, profileID, enabled, rotate).Scan(&shareID)
	return nullableStringPtr(shareID), err
}
