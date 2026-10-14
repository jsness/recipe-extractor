package extractor

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

type anthropicTestTransport struct {
	target    *url.URL
	transport http.RoundTripper
}

func (tr anthropicTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = tr.target.Scheme
	clone.URL.Host = tr.target.Host
	return tr.transport.RoundTrip(clone)
}

func newTestAnthropic(t *testing.T, handler http.HandlerFunc) *AnthropicExtractor {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	target, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	ext := NewAnthropic(AnthropicConfig{APIKey: "test-key", Model: "claude-haiku-5-5"})
	ext.httpClient.Transport = anthropicTestTransport{target: target, transport: srv.Client().Transport}
	return ext
}

func TestAnthropicExtractorTextBlocks(t *testing.T) {
	recipeJSON := `{"title":" Soup ","ingredients":[{"group":"","items":[" salt "]}],"instructions":[" Stir. "],"times":{},"linked_recipe_urls":[]}`
	cases := []struct {
		name    string
		content []map[string]string
	}{
		{
			name:    "older text-only response",
			content: []map[string]string{{"type": "text", "text": recipeJSON}},
		},
		{
			name: "thinking before recipe",
			content: []map[string]string{
				{"type": "thinking", "thinking": "Reasoning", "signature": "signature", "text": "must not be parsed"},
				{"type": "redacted_thinking", "data": "redacted"},
				{"type": "text", "text": recipeJSON},
			},
		},
		{
			name: "JSON split across text blocks",
			content: []map[string]string{
				{"type": "text", "text": recipeJSON[:25]},
				{"type": "thinking", "signature": "signature"},
				{"type": "text", "text": recipeJSON[25:]},
			},
		},
		{
			name: "fenced JSON after thinking",
			content: []map[string]string{
				{"type": "thinking", "signature": "signature"},
				{"type": "text", "text": "```json\n" + recipeJSON + "\n```"},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ext := newTestAnthropic(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost || r.URL.Path != "/v1/messages" {
					t.Errorf("request = %s %s, want POST /v1/messages", r.Method, r.URL.Path)
				}
				if r.Header.Get("x-api-key") != "test-key" || r.Header.Get("anthropic-version") != "2023-06-01" {
					t.Error("missing Anthropic authentication or version header")
				}
				var payload map[string]any
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Errorf("decode request: %v", err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				if payload["model"] != "claude-haiku-5-5" || payload["max_tokens"] != float64(16384) {
					t.Errorf("model = %v, max_tokens = %v", payload["model"], payload["max_tokens"])
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"content": tc.content, "stop_reason": "end_turn"})
			})
			recipe, err := ext.NormalizeRecipe(context.Background(), Input{Text: "Soup recipe"})
			if err != nil {
				t.Fatalf("NormalizeRecipe(): %v", err)
			}
			if recipe.Title != "Soup" || len(recipe.Ingredients) != 1 || len(recipe.Ingredients[0].Items) != 1 || recipe.Ingredients[0].Items[0] != "salt" || len(recipe.Instructions) != 1 || recipe.Instructions[0] != "Stir." {
				t.Fatalf("recipe not normalized: %#v", recipe)
			}
		})
	}
}

func TestAnthropicExtractorResponseFailures(t *testing.T) {
	validRecipe := `{"title":"Soup","ingredients":[{"group":"","items":["salt"]}],"instructions":["Stir."]}`
	cases := []struct {
		name       string
		stopReason string
		content    []map[string]string
		wantError  string
		invalid    bool
	}{
		{
			name: "token limit with valid JSON", stopReason: "max_tokens",
			content:   []map[string]string{{"type": "text", "text": validRecipe}},
			wantError: "16384-token output limit",
		},
		{
			name: "token limit during thinking", stopReason: "max_tokens",
			content:   []map[string]string{{"type": "thinking", "signature": "signature"}},
			wantError: "16384-token output limit",
		},
		{
			name: "context limit with valid JSON", stopReason: "model_context_window_exceeded",
			content:   []map[string]string{{"type": "text", "text": validRecipe}},
			wantError: "model_context_window_exceeded",
		},
		{
			name: "refusal", stopReason: "refusal",
			content:   []map[string]string{{"type": "text", "text": "Cannot comply."}},
			wantError: "refusal",
		},
		{
			name: "thinking without recipe", stopReason: "end_turn",
			content:   []map[string]string{{"type": "thinking", "signature": "signature"}},
			wantError: "no recipe text",
		},
		{
			name: "non-text block with text field", stopReason: "end_turn",
			content:   []map[string]string{{"type": "unknown", "text": validRecipe}},
			wantError: "no recipe text",
		},
		{
			name: "empty text", stopReason: "end_turn",
			content:   []map[string]string{{"type": "text", "text": " \n "}},
			wantError: "no recipe text",
		},
		{name: "no content", stopReason: "end_turn", wantError: "no content"},
		{
			name: "malformed recipe", stopReason: "end_turn",
			content:   []map[string]string{{"type": "text", "text": `{"title":`}},
			wantError: "failed to parse model json", invalid: true,
		},
		{
			name: "incomplete recipe", stopReason: "end_turn",
			content:   []map[string]string{{"type": "text", "text": `{"title":"Soup"}`}},
			wantError: "invalid recipe", invalid: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ext := newTestAnthropic(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{"content": tc.content, "stop_reason": tc.stopReason})
			})
			_, err := ext.NormalizeRecipe(context.Background(), Input{})
			if err == nil || !strings.Contains(err.Error(), tc.wantError) {
				t.Fatalf("error = %v, want %q", err, tc.wantError)
			}
			if errors.Is(err, ErrInvalidRecipe) != tc.invalid {
				t.Fatalf("ErrInvalidRecipe = %v, want %v: %v", errors.Is(err, ErrInvalidRecipe), tc.invalid, err)
			}
		})
	}
}
