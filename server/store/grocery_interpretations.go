package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

type GroceryInterpretation struct {
	RecipeID   string
	SourceLine string
	Correction string
}

func (s *Store) GetGroceryInterpretation(ctx context.Context, profileID, recipeID, sourceLine string) (string, error) {
	const query = `
		SELECT correction FROM grocery_interpretations
		WHERE profile_id = $1 AND recipe_id = $2 AND source_line = $3
	`
	var correction string
	err := s.Pool.QueryRow(ctx, query, profileID, recipeID, sourceLine).Scan(&correction)
	return correction, err
}

func (s *Store) SaveGroceryInterpretation(ctx context.Context, profileID string, plan *WeeklyPlan, input GroceryInterpretation) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := saveWeeklyPlan(ctx, tx, profileID, plan); err != nil {
			return err
		}
		const query = `
			INSERT INTO grocery_interpretations (profile_id, recipe_id, source_line, correction)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (profile_id, recipe_id, source_line) DO UPDATE SET correction = EXCLUDED.correction
		`
		_, err := tx.Exec(ctx, query, profileID, input.RecipeID, input.SourceLine, input.Correction)
		return err
	})
}
