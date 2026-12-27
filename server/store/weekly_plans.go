package store

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

var ErrWeeklyPlanConflict = errors.New("weekly plan changed")

type WeeklyPlan struct {
	WeekStart             string `json:"-"`
	Revision              int    `json:"-"`
	DefaultServings       int
	Meals                 []PlannedMeal
	Groceries             []GroceryItem
	Corrections           map[string]string
	Choices               map[string]string
	IngredientRefinements map[string]IngredientRefinement
}

type IngredientRefinement struct {
	Line  string
	Name  string
	Aisle string
}

type PlannedMeal struct {
	ID           string
	RecipeID     string
	Title        string
	Ingredients  []IngredientGroup
	Yield        *string
	Servings     int
	BaseServings int
	Day          *int
}

type GrocerySource struct {
	ID       string
	Recipe   string
	Group    string
	Original string
	Display  string
	Options  []string
	Choice   string
	ToTaste  bool
	Scale    float64
	Min      float64
	Max      float64
}

type GroceryItem struct {
	ID          string
	Name        string
	Aisle       string
	Group       string
	Kind        string
	Unit        string
	PackageSize string
	Min         float64
	Max         float64
	OnHand      float64
	Purchased   float64
	Review      bool
	Manual      bool
	Status      string
	Recheck     bool
	PreviousMin float64
	PreviousMax float64
	Sources     []GrocerySource
}

func (s *Store) GetWeeklyPlan(ctx context.Context, profileID, weekStart string) (WeeklyPlan, error) {
	const query = `
		SELECT COALESCE(w.revision, 0), w.contents
		FROM profiles p
		LEFT JOIN weekly_plans w ON w.profile_id = p.id AND w.week_start = $2
		WHERE p.id = $1
	`
	plan := WeeklyPlan{WeekStart: weekStart, Meals: []PlannedMeal{}, Groceries: []GroceryItem{}}
	var raw []byte
	if err := s.Pool.QueryRow(ctx, query, profileID, weekStart).Scan(&plan.Revision, &raw); err != nil {
		return WeeklyPlan{}, err
	}
	if plan.Revision != 0 {
		if err := json.Unmarshal(raw, &plan); err != nil {
			return WeeklyPlan{}, err
		}
	}
	return plan, nil
}

type weeklyPlanWriter interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (s *Store) SaveWeeklyPlan(ctx context.Context, profileID string, plan *WeeklyPlan) error {
	return saveWeeklyPlan(ctx, s.Pool, profileID, plan)
}

func saveWeeklyPlan(ctx context.Context, writer weeklyPlanWriter, profileID string, plan *WeeklyPlan) error {
	raw, err := json.Marshal(plan)
	if err != nil {
		return err
	}

	var revision int
	if plan.Revision == 0 {
		const insert = `
			INSERT INTO weekly_plans (profile_id, week_start, revision, contents)
			VALUES ($1, $2, 1, $3)
			ON CONFLICT DO NOTHING
			RETURNING revision
		`
		err = writer.QueryRow(ctx, insert, profileID, plan.WeekStart, raw).Scan(&revision)
	} else {
		const update = `
			UPDATE weekly_plans SET contents = $3, revision = revision + 1
			WHERE profile_id = $1 AND week_start = $2 AND revision = $4
			RETURNING revision
		`
		err = writer.QueryRow(ctx, update, profileID, plan.WeekStart, raw, plan.Revision).Scan(&revision)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrWeeklyPlanConflict
	}
	if err != nil {
		return err
	}
	plan.Revision = revision
	return nil
}
