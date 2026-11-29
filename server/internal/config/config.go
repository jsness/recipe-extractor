package config

import (
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr                string
	FrontendDevProxyURL     string
	PublicBaseURL           string
	DatabaseURL             string
	Extractor               string
	LLMOnlyExtraction       bool
	OpenAIAPIKey            string
	OpenAIModel             string
	OpenAIBaseURL           string
	OpenAIProjectID         string
	OpenAIOrganizationID    string
	OpenAITimeoutSeconds    int
	AnthropicAPIKey         string
	AnthropicModel          string
	AnthropicTimeoutSeconds int
	LocalLLMAPIKey          string
	LocalLLMModel           string
	LocalLLMBaseURL         string
	LocalLLMTimeoutSeconds  int
}

func LoadFromEnv() Config {
	addr := getenv("HTTP_ADDR", ":8080")
	db := getenv("DATABASE_URL", "postgres://postgres:postgres@localhost:5433/recipes?sslmode=disable")
	return Config{
		HTTPAddr:                addr,
		FrontendDevProxyURL:     getenv("FRONTEND_DEV_PROXY_URL", ""),
		PublicBaseURL:           getenv("PUBLIC_BASE_URL", ""),
		DatabaseURL:             db,
		Extractor:               getenv("EXTRACTOR", "openai"),
		LLMOnlyExtraction:       getenvBool("LLM_ONLY_EXTRACTION", false),
		OpenAIAPIKey:            getenv("OPENAI_API_KEY", ""),
		OpenAIModel:             getenv("OPENAI_MODEL", "gpt-5-mini"),
		OpenAIBaseURL:           getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIProjectID:         getenv("OPENAI_PROJECT_ID", ""),
		OpenAIOrganizationID:    getenv("OPENAI_ORGANIZATION_ID", ""),
		OpenAITimeoutSeconds:    getenvInt("OPENAI_TIMEOUT_SECONDS", 45),
		AnthropicAPIKey:         getenv("ANTHROPIC_API_KEY", ""),
		AnthropicModel:          getenv("ANTHROPIC_MODEL", "claude-sonnet-4-6"),
		AnthropicTimeoutSeconds: getenvInt("ANTHROPIC_TIMEOUT_SECONDS", 45),
		LocalLLMAPIKey:          getenv("LOCAL_LLM_API_KEY", ""),
		LocalLLMModel:           getenv("LOCAL_LLM_MODEL", "llama3.1"),
		LocalLLMBaseURL:         getenv("LOCAL_LLM_BASE_URL", "http://localhost:11434/v1"),
		LocalLLMTimeoutSeconds:  getenvInt("LOCAL_LLM_TIMEOUT_SECONDS", 45),
	}
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	parsed, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return parsed
}

func getenvBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	parsed, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return parsed
}
