package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5"
)

var (
	ErrDestinationProfileNotFound = errors.New("destination profile not found")
	ErrRecipeAlreadyInProfile     = errors.New("recipe already in destination profile")
)

func (s *Store) CopyRecipeToProfile(ctx context.Context, profileID, recipeID, destinationID string) (string, error) {
	const q = `
		WITH source AS (
			SELECT title, ingredients, instructions, yield, times, notes, source_url, reminder
			FROM recipes
			WHERE profile_id = $1 AND id = $2
		), destination AS (
			SELECT id FROM profiles WHERE id = $3 FOR KEY SHARE
		), copied AS (
			INSERT INTO recipes (profile_id, title, ingredients, instructions, yield, times, notes, source_url, reminder)
			SELECT destination.id, source.title, source.ingredients, source.instructions, source.yield,
			       source.times, source.notes, source.source_url, source.reminder
			FROM source CROSS JOIN destination
			ON CONFLICT (profile_id, source_url) DO NOTHING
			RETURNING id::text
		)
		SELECT EXISTS (SELECT 1 FROM source), EXISTS (SELECT 1 FROM destination), (SELECT id FROM copied)
	`
	var sourceExists, destinationExists bool
	var copiedID sql.NullString
	err := s.Pool.QueryRow(ctx, q, profileID, recipeID, destinationID).
		Scan(&sourceExists, &destinationExists, &copiedID)
	if err != nil {
		return "", err
	}
	switch {
	case !sourceExists:
		return "", pgx.ErrNoRows
	case !destinationExists:
		return "", ErrDestinationProfileNotFound
	case !copiedID.Valid:
		return "", ErrRecipeAlreadyInProfile
	default:
		return copiedID.String, nil
	}
}
