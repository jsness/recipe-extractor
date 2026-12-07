package scraper

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"

	"github.com/jsness/recipe-extractor/server/extractor"
)

func TestJSONLDMainEntitySelectionFromHTML(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("testdata", "mainentity.html"))
	if err != nil {
		t.Fatal(err)
	}

	ext := extractor.NewJSONLDExtractor(nil, log.New(io.Discard, "", 0))
	recipe, err := ext.NormalizeRecipe(context.Background(), extractor.Input{
		SourceURL: "https://example.com/sourdough",
		JSONLD:    extractJSONLD(string(page)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if recipe.Title != "Country Sourdough" {
		t.Fatalf("recipe.Title = %q, want the mainEntity-linked recipe %q instead of an earlier recommendation", recipe.Title, "Country Sourdough")
	}
	if len(recipe.Instructions) != 3 {
		t.Fatalf("instructions = %#v, want the three linked recipe steps", recipe.Instructions)
	}
}
