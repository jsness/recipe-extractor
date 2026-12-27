package store

import (
	"context"
	"database/sql"

	"github.com/jackc/pgx/v5"
)

func (s *Store) GetRecipeByID(ctx context.Context, profileID, id string) (Recipe, error) {
	const q = `
		SELECT id::text, title, ingredients, instructions, yield, times, notes, source_url, linked_recipe_urls, created_at, reminder
		FROM recipes
		WHERE id = $1 AND profile_id = $2
	`
	return scanRecipe(s.Pool.QueryRow(ctx, q, id, profileID))
}

func scanRecipe(row pgx.Row) (Recipe, error) {
	var r Recipe
	var ingredientsRaw, instructionsRaw, timesRaw, linkedURLsRaw []byte
	var yield, notes, reminder sql.NullString

	err := row.Scan(
		&r.ID, &r.Title, &ingredientsRaw, &instructionsRaw,
		&yield, &timesRaw, &notes, &r.SourceURL, &linkedURLsRaw, &r.CreatedAt, &reminder,
	)
	if err != nil {
		return Recipe{}, err
	}

	if err := decodeRecipeRow(&r, ingredientsRaw, instructionsRaw, timesRaw, linkedURLsRaw, yield, notes); err != nil {
		return Recipe{}, err
	}
	r.Reminder = nullableStringPtr(reminder)
	return r, nil
}

func (s *Store) UpdateRecipeReminder(ctx context.Context, profileID, id string, reminder *string) error {
	result, err := s.Pool.Exec(ctx, `UPDATE recipes SET reminder = $3 WHERE id = $1 AND profile_id = $2`, id, profileID, reminder)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) ListRecipes(ctx context.Context, profileID string) ([]RecipeSummary, error) {
	const q = `
		SELECT id::text, title, created_at, yield, reminder
		FROM recipes
		WHERE profile_id = $1
		ORDER BY created_at DESC
	`

	rows, err := s.Pool.Query(ctx, q, profileID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var recipes []RecipeSummary
	for rows.Next() {
		var r RecipeSummary
		if err := rows.Scan(&r.ID, &r.Title, &r.CreatedAt, &r.Yield, &r.Reminder); err != nil {
			return nil, err
		}
		recipes = append(recipes, r)
	}
	return recipes, rows.Err()
}

func (s *Store) DeleteRecipe(ctx context.Context, profileID, id string) (bool, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)

	const clearExtractionQ = `
		UPDATE recipe_extractions
		SET
			recipe_id = NULL,
			updated_at = now()
		WHERE profile_id = $1 AND recipe_id = $2
	`
	if _, err := tx.Exec(ctx, clearExtractionQ, profileID, id); err != nil {
		return false, err
	}

	const deleteRecipeQ = `
		DELETE FROM recipes
		WHERE id = $1 AND profile_id = $2
	`

	result, err := tx.Exec(ctx, deleteRecipeQ, id, profileID)
	if err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}

	return result.RowsAffected() > 0, nil
}

func (s *Store) UpsertRecipe(ctx context.Context, profileID string, input RecipeInput) (string, error) {
	ingredientsJSON, instructionsJSON, timesJSON, linkedURLsJSON, err := marshalRecipeInput(input)
	if err != nil {
		return "", err
	}

	const q = `
		INSERT INTO recipes (profile_id, title, ingredients, instructions, yield, times, notes, source_url, linked_recipe_urls)
		VALUES ($1, $2, $3::jsonb, $4::jsonb, $5, $6::jsonb, $7, $8, $9::jsonb)
		ON CONFLICT (profile_id, source_url) DO UPDATE
		SET
			title = EXCLUDED.title,
			ingredients = EXCLUDED.ingredients,
			instructions = EXCLUDED.instructions,
			yield = EXCLUDED.yield,
			times = EXCLUDED.times,
			notes = EXCLUDED.notes,
			linked_recipe_urls = EXCLUDED.linked_recipe_urls
		RETURNING id::text
	`

	var recipeID string
	err = s.Pool.QueryRow(
		ctx,
		q,
		profileID,
		input.Title,
		ingredientsJSON,
		instructionsJSON,
		input.Yield,
		timesJSON,
		input.Notes,
		input.SourceURL,
		linkedURLsJSON,
	).Scan(&recipeID)
	if err != nil {
		return "", err
	}
	return recipeID, nil
}
