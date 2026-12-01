package config

import "testing"

func validEnv() map[string]string {
	return map[string]string{
		"GOOGLE_CLOUD_PROJECT":  "test-project",
		"GOOGLE_CLOUD_LOCATION": "us-central1",
		"GEMINI_MODEL":          "gemini-2.5-flash",
		"OLLAMA_BASE_URL":       "http://localhost:11434",
		"EMBEDDING_MODEL":       "nomic-embed-text",
	}
}

func mapGetenv(env map[string]string) func(string) string {
	return func(key string) string { return env[key] }
}

func TestLoad_DefaultsAndAddress(t *testing.T) {
	cfg, err := load(mapGetenv(validEnv()))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Host != "127.0.0.1" || cfg.Port != 8080 || cfg.Address() != "127.0.0.1:8080" {
		t.Fatalf("unexpected address: %s", cfg.Address())
	}
	if cfg.AppEnv != "local" || cfg.LogLevel != "INFO" || cfg.DLPMode != "cloud" {
		t.Fatalf("unexpected defaults: env=%q log=%q dlp=%q", cfg.AppEnv, cfg.LogLevel, cfg.DLPMode)
	}
	if cfg.EmbeddingProvider != "ollama" || cfg.EmbeddingDimensions != 768 || cfg.PolicyMaxDistance != 0.50 {
		t.Fatalf("unexpected embedding defaults: %+v", cfg)
	}
}

func TestLoad_LocalModelOverrides(t *testing.T) {
	env := validEnv()
	env["USE_LOCAL_MODEL"] = "true"
	env["LOCAL_MODEL_THINK"] = "true"
	env["PORT"] = "9090"
	env["EMBEDDING_DIMENSIONS"] = "1024"
	env["POLICY_MAX_DISTANCE"] = "0.75"

	cfg, err := load(mapGetenv(env))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !cfg.UseLocalModel || !cfg.LocalModelThink || cfg.Port != 9090 || cfg.EmbeddingDimensions != 1024 || cfg.PolicyMaxDistance != 0.75 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestLoad_ValidationErrors(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"missing project", func(e map[string]string) { delete(e, "GOOGLE_CLOUD_PROJECT") }},
		{"invalid port", func(e map[string]string) { e["PORT"] = "70000" }},
		{"local model missing think flag", func(e map[string]string) { e["USE_LOCAL_MODEL"] = "true" }},
		{"unsupported embedding provider", func(e map[string]string) { e["EMBEDDING_PROVIDER"] = "openai" }},
		{"invalid embedding dimensions", func(e map[string]string) { e["EMBEDDING_DIMENSIONS"] = "0" }},
		{"negative policy max distance", func(e map[string]string) { e["POLICY_MAX_DISTANCE"] = "-0.1" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := validEnv()
			tc.mutate(env)
			if _, err := load(mapGetenv(env)); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
