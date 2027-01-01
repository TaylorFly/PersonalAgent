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

func TestDotEnvFillsMissingValuesWithoutOverridingEnv(t *testing.T) {
	setupConfigEnv(t)
	t.Setenv("OPENAI_MODEL", "from-env")
	t.Setenv("TAVILY_SEARCH_API_KEY", "")
	_ = os.Unsetenv("TAVILY_SEARCH_API_KEY")

	const file = `OPENAI_MODEL="from-file"
TAVILY_SEARCH_API_KEY=from-file-key
`
	if err := os.WriteFile(".env", []byte(file), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OpenAI.Model != "from-env" {
		t.Fatalf("process env should override .env, got %q", cfg.OpenAI.Model)
	}
	if cfg.TavilySearchAPIKey != "from-file-key" {
		t.Fatalf("expected missing key from .env, got %q", cfg.TavilySearchAPIKey)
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
