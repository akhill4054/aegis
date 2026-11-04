package config

import (
	"strings"
	"testing"
)

func TestLoadDefaultsHostAndPort(t *testing.T) {
	values := map[string]string{
		"GOOGLE_CLOUD_PROJECT":      "example-project",
		"GOOGLE_CLOUD_LOCATION":     "us-central1",
		"GOOGLE_GENAI_USE_VERTEXAI": "true",
		"GEMINI_MODEL":              "gemini-2.5-flash",
	}

	cfg, err := load(func(key string) string { return values[key] })
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Host != defaultHost || cfg.Port != defaultPort {
		t.Fatalf("unexpected address defaults: %s", cfg.Address())
	}
	if cfg.Project != values["GOOGLE_CLOUD_PROJECT"] || cfg.GeminiModel != values["GEMINI_MODEL"] {
		t.Fatalf("unexpected model configuration: %+v", cfg)
	}
}

func TestLoadRejectsMissingVertexConfiguration(t *testing.T) {
	_, err := load(func(string) string { return "" })
	if err == nil || !strings.Contains(err.Error(), "GOOGLE_CLOUD_PROJECT is required") {
		t.Fatalf("expected required project error, got %v", err)
	}
}

func TestLoadRejectsInvalidPort(t *testing.T) {
	values := map[string]string{
		"PORT":                      "70000",
		"GOOGLE_CLOUD_PROJECT":      "example-project",
		"GOOGLE_CLOUD_LOCATION":     "us-central1",
		"GOOGLE_GENAI_USE_VERTEXAI": "true",
		"GEMINI_MODEL":              "gemini-2.5-flash",
	}
	_, err := load(func(key string) string { return values[key] })
	if err == nil || !strings.Contains(err.Error(), "PORT must") {
		t.Fatalf("expected invalid port error, got %v", err)
	}
}
