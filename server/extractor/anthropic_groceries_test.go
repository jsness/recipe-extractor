package extractor

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

func TestAnthropicSuggestIngredient(t *testing.T) {
	const ingredient = "2 (14-oz) cans diced tomatoes, drained"
	const suggestion = `{"ingredient":"diced tomatoes","amount":"2","unit":"can","package_size":"14 oz","optional":false,"to_taste":false}`
	for _, tc := range []struct {
		name, content string
		wantErr       bool
		wantNil       bool
	}{
		{name: "structured suggestion", content: " ```json\n" + suggestion + "\n``` "},
		{name: "abstain", content: "null", wantNil: true},
		{name: "invalid field", content: `{"ingredient":"tomatoes","quantity":2}`, wantErr: true},
		{name: "trailing object", content: suggestion + " {}", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ext := newTestAnthropic(t, func(w http.ResponseWriter, r *http.Request) {
				var payload struct {
					MaxTokens int    `json:"max_tokens"`
					Model     string `json:"model"`
					Messages  []struct {
						Role    string `json:"role"`
						Content string `json:"content"`
					} `json:"messages"`
				}
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
					return
				}
				if payload.MaxTokens != 1024 || payload.Model != "claude-haiku-5-5" || len(payload.Messages) != 1 {
					t.Errorf("unexpected grocery request: %+v", payload)
					return
				}
				var input map[string]string
				if err := json.Unmarshal([]byte(payload.Messages[0].Content), &input); err != nil {
					t.Error(err)
					return
				}
				if len(input) != 1 || input["ingredient_line"] != ingredient {
					t.Errorf("unexpected forwarded data: %+v", input)
				}
				_ = json.NewEncoder(w).Encode(map[string]any{
					"content":     []map[string]string{{"type": "text", "text": tc.content}},
					"stop_reason": "end_turn",
				})
			})
			got, err := ext.SuggestIngredient(context.Background(), ingredient)
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantErr || tc.wantNil {
				if got != nil {
					t.Fatalf("unexpected suggestion: %+v", got)
				}
			} else if got == nil || got.Ingredient != "diced tomatoes" || got.PackageSize != "14 oz" {
				t.Fatalf("unexpected suggestion: %+v", got)
			}
		})
	}
}
