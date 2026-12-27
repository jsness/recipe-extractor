package core

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	migratelite "github.com/jsness/go-migrate-lite"

	"github.com/jsness/recipe-extractor/server/extractor"
	"github.com/jsness/recipe-extractor/server/internal/db"
	"github.com/jsness/recipe-extractor/server/migrations"
	"github.com/jsness/recipe-extractor/server/store"
	"github.com/jsness/recipe-extractor/server/wayback"
	"github.com/jsness/recipe-extractor/server/worker"
)

var (
	ErrRecipeAlreadyExtracted     = errors.New("recipe already extracted")
	ErrRecipeExtractionInProgress = errors.New("recipe extraction in progress")
)

type RecipeDetail struct {
	Recipe         store.Recipe
	RelatedRecipes []store.RelatedRecipe
}

type App struct {
	pool         *pgxpool.Pool
	ownsPool     bool
	store        *store.Store
	worker       *worker.Worker
	wayback      *wayback.Client
	groceryModel *extractor.AnthropicExtractor
}

func Open(ctx context.Context, cfg Config, logger *log.Logger) (*App, error) {
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}

	if err := Migrate(ctx, pool, logger); err != nil {
		pool.Close()
		return nil, err
	}

	app, err := New(pool, cfg, logger)
	if err != nil {
		pool.Close()
		return nil, err
	}
	app.ownsPool = true
	return app, nil
}

func New(pool *pgxpool.Pool, cfg Config, logger *log.Logger) (*App, error) {
	s := store.New(pool)
	w, err := worker.New(cfg.workerConfig(), s, logger)
	if err != nil {
		return nil, err
	}

	app := &App{
		pool:    pool,
		store:   s,
		worker:  w,
		wayback: wayback.NewWithLogger(10*time.Second, logger),
	}
	if strings.TrimSpace(cfg.AnthropicAPIKey) != "" && strings.TrimSpace(cfg.AnthropicModel) != "" {
		app.groceryModel = extractor.NewAnthropic(extractor.AnthropicConfig{
			APIKey: cfg.AnthropicAPIKey, Model: cfg.AnthropicModel,
			Timeout: time.Duration(cfg.AnthropicTimeoutSeconds) * time.Second,
		})
	}
	return app, nil
}

func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *log.Logger) error {
	if logger != nil {
		logger.Printf("running migrations")
	}
	return migratelite.Run(ctx, pool, migrations.SQL)
}

func (a *App) Close() {
	if a.ownsPool && a.pool != nil {
		a.pool.Close()
	}
}

func (a *App) Store() *store.Store {
	return a.store
}

func (a *App) Worker() *worker.Worker {
	return a.worker
}

func (a *App) RunWorker(ctx context.Context) {
	a.worker.Run(ctx)
}

func (a *App) ListProfiles(ctx context.Context) ([]store.Profile, error) {
	return a.store.ListProfiles(ctx)
}

func (a *App) CreateProfile(ctx context.Context, name string) (store.Profile, error) {
	return a.store.CreateProfile(ctx, name)
}

func (a *App) CreateRecipeExtraction(ctx context.Context, profileID, sourceURL string) (store.RecipeExtraction, error) {
	existing, err := a.store.GetRecipeExtractionBySourceURL(ctx, profileID, sourceURL)
	if err != nil {
		return store.RecipeExtraction{}, err
	}
	if err := checkExistingExtraction(existing); err != nil {
		return store.RecipeExtraction{}, err
	}

	return a.store.CreateRecipeExtraction(ctx, profileID, sourceURL)
}

func checkExistingExtraction(existing *store.RecipeExtraction) error {
	if existing == nil {
		return nil
	}
	switch existing.Status {
	case "done":
		if existing.RecipeID == nil {
			return nil
		}
		return ErrRecipeAlreadyExtracted
	case "queued", "extracting":
		return ErrRecipeExtractionInProgress
	}
	return nil
}

func (a *App) ListRecipes(ctx context.Context, profileID string) ([]store.RecipeSummary, error) {
	return a.store.ListRecipes(ctx, profileID)
}

func (a *App) GetRecipe(ctx context.Context, profileID, id string) (RecipeDetail, error) {
	recipe, err := a.store.GetRecipeByID(ctx, profileID, id)
	if err != nil {
		return RecipeDetail{}, err
	}

	related, err := a.store.GetRelatedRecipes(ctx, profileID, id)
	if err != nil {
		return RecipeDetail{}, err
	}

	return RecipeDetail{
		Recipe:         recipe,
		RelatedRecipes: related,
	}, nil
}

func (a *App) GetSharedRecipe(ctx context.Context, shareID string) (store.Recipe, error) {
	return a.store.GetSharedRecipe(ctx, shareID)
}

func (a *App) GetRecipeShare(ctx context.Context, profileID, id string) (*string, error) {
	return a.store.GetRecipeShare(ctx, profileID, id)
}

func (a *App) SetRecipeShare(ctx context.Context, profileID, id string, enabled, rotate bool) (*string, error) {
	return a.store.SetRecipeShare(ctx, profileID, id, enabled, rotate)
}

func (a *App) CopyRecipeToProfile(ctx context.Context, profileID, recipeID, destinationID string) (string, error) {
	return a.store.CopyRecipeToProfile(ctx, profileID, recipeID, destinationID)
}

func (a *App) GetRecipeExtraction(ctx context.Context, profileID, id string) (store.RecipeExtraction, error) {
	return a.store.GetRecipeExtractionByID(ctx, profileID, id)
}

func (a *App) DeleteRecipe(ctx context.Context, profileID, id string) (bool, error) {
	return a.store.DeleteRecipe(ctx, profileID, id)
}

func normalizeReminder(text string) *string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	return &text
}

func (a *App) UpdateRecipeReminder(ctx context.Context, profileID, id, reminder string) (RecipeDetail, error) {
	if err := a.store.UpdateRecipeReminder(ctx, profileID, id, normalizeReminder(reminder)); err != nil {
		return RecipeDetail{}, err
	}
	return a.GetRecipe(ctx, profileID, id)
}

func (a *App) FindArchivedSnapshot(ctx context.Context, sourceURL string) (*wayback.Snapshot, error) {
	return a.wayback.Lookup(ctx, sourceURL)
}

func IsNotFound(err error) bool {
	return errors.Is(err, pgx.ErrNoRows)
}
