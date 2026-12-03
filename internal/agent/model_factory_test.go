package agent

import "testing"

func TestStripOllamaPrefix(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"ollama_chat/qwen3.5:9b", "qwen3.5:9b"},
		{"  ollama/llama3:8b  ", "llama3:8b"},
		{"qwen3.5:9b", "qwen3.5:9b"},
	}

	for _, tc := range tests {
		if got := stripOllamaPrefix(tc.in); got != tc.want {
			t.Fatalf("stripOllamaPrefix(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestOllamaChatBaseURL(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"http://localhost:11434", "http://localhost:11434/v1"},
		{"http://localhost:11434/", "http://localhost:11434/v1"},
		{"http://localhost:11434/v1", "http://localhost:11434/v1"},
		{"  http://localhost:11434/v1/  ", "http://localhost:11434/v1"},
	}

	for _, tc := range tests {
		if got := ollamaChatBaseURL(tc.in); got != tc.want {
			t.Fatalf("ollamaChatBaseURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
