package config

import "testing"

func TestCloudCredentialRequiresExplicitSelection(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unrelated-test-value")
	t.Setenv("OLLAMA_BASE_URL", "http://localhost:11434/v1/")
	t.Setenv("OLLAMA_MODEL", "private-model")
	cases := []struct{ provider, key, expectedProvider, expectedKey string }{
		{"", "test-only", "local", ""},
		{"unknown", "test-only", "local", ""},
		{"local", "test-only", "local", ""},
		{"auto", "", "auto", ""},
		{"openrouter", "", "openrouter", ""},
		{"OPENROUTER", "test-only", "openrouter", "test-only"},
		{"ollama", "test-only", "ollama", ""},
	}
	for _, v := range cases {
		t.Setenv("AI_PROVIDER", v.provider)
		t.Setenv("OPENROUTER_API_KEY", v.key)
		cfg := Load()
		if cfg.AIProvider != v.expectedProvider || cfg.OpenAIAPIKey != v.expectedKey {
			t.Fatalf("unexpected credential policy for provider %q", v.provider)
		}
		if cfg.AIProvider == "ollama" && (cfg.OpenAIModel != "private-model" || cfg.OpenAIBaseURL != "http://localhost:11434/v1") {
			t.Fatal("local overrides ignored")
		}
	}
}
