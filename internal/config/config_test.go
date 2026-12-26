package config

import (
	"os"
	"strings"
	"testing"
)

func setupConfigEnv(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, key := range []string{"DATABASE_URL", "JWT_SECRET", "OPENAI_MODEL", "OPENAI_BASE_URL", "OPENAI_API_KEY"} {
		t.Setenv(key, "test")
	}
}

func TestDotEnvOverridesExportedValuesOnRestart(t *testing.T) {
	setupConfigEnv(t)
	t.Setenv("TAVILY_SEARCH_API_KEY", "old-key")
	const file = `OPENAI_MODEL="from file"
TAVILY_SEARCH_API_KEY=test-key
`
	if err := os.WriteFile(".env", []byte(file), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TavilySearchAPIKey != "test-key" {
		t.Fatal("expected Tavily key from .env")
	}
	if cfg.OpenAI.Model != "from file" || cfg.OpenAI.APIKey != "test" {
		t.Fatal("expected file values with environment fallback for missing keys")
	}
}

func TestInvalidDotEnv(t *testing.T) {
	setupConfigEnv(t)
	if err := os.WriteFile(".env", []byte(`JWT_SECRET="unterminated-secret`), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), ".env") || strings.Contains(err.Error(), "unterminated-secret") {
		t.Fatal("expected a .env error without file contents")
	}
}
