package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Thinking and answer tokens share this budget on newer Claude models.
const anthropicMaxTokens = 16384

type AnthropicConfig struct {
	APIKey  string
	Model   string
	Timeout time.Duration
}

type AnthropicExtractor struct {
	cfg        AnthropicConfig
	httpClient *http.Client
}

func NewAnthropic(cfg AnthropicConfig) *AnthropicExtractor {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	return &AnthropicExtractor{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: timeout},
	}
}

func (e *AnthropicExtractor) NormalizeRecipe(ctx context.Context, input Input) (Recipe, error) {
	if strings.TrimSpace(e.cfg.APIKey) == "" {
		return Recipe{}, fmt.Errorf("ANTHROPIC_API_KEY is not configured")
	}

	payload := map[string]any{
		"model":      e.cfg.Model,
		"max_tokens": anthropicMaxTokens,
		"system":     systemPrompt,
		"messages": []map[string]string{
			{
				"role":    "user",
				"content": buildPrompt(input),
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return Recipe{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.anthropic.com/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Recipe{}, err
	}
	req.Header.Set("x-api-key", e.cfg.APIKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Content-Type", "application/json")

	res, err := e.httpClient.Do(req)
	if err != nil {
		return Recipe{}, err
	}
	defer res.Body.Close()

	resBody, err := io.ReadAll(io.LimitReader(res.Body, 2*1024*1024))
	if err != nil {
		return Recipe{}, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Recipe{}, fmt.Errorf("anthropic request failed: status=%d body=%s", res.StatusCode, string(resBody))
	}

	var msg anthropicMessageResponse
	if err := json.Unmarshal(resBody, &msg); err != nil {
		return Recipe{}, err
	}
	// Provider limits and refusals are not invalid source content: trying another
	// archived page cannot fix them. Never accept a potentially partial recipe.
	switch msg.StopReason {
	case "max_tokens":
		return Recipe{}, fmt.Errorf("anthropic response exceeded the %d-token output limit (thinking and recipe combined)", anthropicMaxTokens)
	case "model_context_window_exceeded", "refusal":
		return Recipe{}, fmt.Errorf("anthropic response stopped: %s", msg.StopReason)
	}
	if len(msg.Content) == 0 {
		return Recipe{}, fmt.Errorf("anthropic returned no content")
	}

	var text strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	content := strings.TrimSpace(text.String())
	if content == "" {
		return Recipe{}, fmt.Errorf("anthropic returned no recipe text")
	}

	// Strip markdown code fences if present
	if strings.HasPrefix(content, "```") {
		lines := strings.SplitN(content, "\n", 2)
		if len(lines) == 2 {
			content = strings.TrimSuffix(strings.TrimSpace(lines[1]), "```")
		}
	}

	var recipe Recipe
	if err := json.Unmarshal([]byte(content), &recipe); err != nil {
		return Recipe{}, fmt.Errorf("%w: failed to parse model json: %v", ErrInvalidRecipe, err)
	}

	normalizeRecipe(&recipe)
	if err := validateRecipe(recipe); err != nil {
		return Recipe{}, err
	}

	return recipe, nil
}

type anthropicMessageResponse struct {
	StopReason string `json:"stop_reason"`
	Content    []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
}
