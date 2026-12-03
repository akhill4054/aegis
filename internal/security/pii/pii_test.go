package pii

import (
	"context"
	"strings"
	"testing"

	"aegis/internal/config"
)

func TestMockDLPClient_RoundTripAndDeterminism(t *testing.T) {
	client := NewMockDLPClient()
	ctx := context.Background()

	input := "My name is John Doe, email john@example.com, phone +919876543210, account number AC12345678, SSN 123-45-6789."
	tok1, err := client.Tokenize(ctx, input, "int-1")
	if err != nil {
		t.Fatalf("Tokenize: %v", err)
	}
	tok2, err := client.Tokenize(ctx, input, "int-1")
	if err != nil {
		t.Fatalf("Tokenize second call: %v", err)
	}
	if tok1 != tok2 {
		t.Fatalf("expected deterministic tokens:\n%s\n!=\n%s", tok1, tok2)
	}

	for _, leak := range []string{"John Doe", "john@example.com", "+919876543210", "AC12345678", "123-45-6789"} {
		if strings.Contains(tok1, leak) {
			t.Fatalf("tokenized output leaked %q: %s", leak, tok1)
		}
	}

	restored, err := client.Detokenize(ctx, tok1, "int-1")
	if err != nil {
		t.Fatalf("Detokenize: %v", err)
	}
	if restored != input {
		t.Fatalf("round-trip mismatch:\ngot:  %q\nwant: %q", restored, input)
	}
}

func TestMockDLPClient_ScopeIsolationAndBoundaries(t *testing.T) {
	client := NewMockDLPClient()
	ctx := context.Background()

	tokA, _ := client.Tokenize(ctx, "email a@b.com", "scope-a")
	tokB, _ := client.Tokenize(ctx, "email a@b.com", "scope-b")
	if tokA == tokB {
		t.Fatalf("expected distinct tokens across scopes, got %q", tokA)
	}

	// Token from scope-a must not detokenize in scope-b.
	unchanged, _ := client.Detokenize(ctx, tokA, "scope-b")
	if unchanged != tokA {
		t.Fatalf("cross-scope detokenize leaked value: %q", unchanged)
	}

	// Digits embedded in words or after ':' must not be tokenized as phone numbers.
	boundaryText := "ref:9876543210 code9876543210x"
	got, _ := client.Tokenize(ctx, boundaryText, "scope-a")
	if got != boundaryText {
		t.Fatalf("boundary text should be unchanged, got %q", got)
	}
}

func TestResolveDLPMode(t *testing.T) {
	tests := []struct {
		mode    string
		env     string
		want    string
		wantErr bool
	}{
		{"", "local", DLPModeCloud, false},
		{"mock", "local", DLPModeMock, false},
		{"MOCK", "dev", DLPModeMock, false},
		{"cloud", "prod", DLPModeCloud, false},
		{"mock", "prod", "", true},
		{"mock", "production", "", true},
		{"invalid", "local", "", true},
	}

	for _, tc := range tests {
		got, err := resolveDLPMode(tc.mode, tc.env)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("resolveDLPMode(%q, %q) expected error", tc.mode, tc.env)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Fatalf("resolveDLPMode(%q, %q) = (%q, %v), want (%q, nil)", tc.mode, tc.env, got, err, tc.want)
		}
	}
}

func TestNewPIIService_MockMode(t *testing.T) {
	svc, err := NewPIIService(context.Background(), config.Config{DLPMode: "mock", AppEnv: "local"})
	if err != nil {
		t.Fatalf("NewPIIService: %v", err)
	}
	if svc.Mode() != DLPModeMock {
		t.Fatalf("Mode() = %q, want %q", svc.Mode(), DLPModeMock)
	}
	if _, err := svc.CryptoConfig(); err == nil {
		t.Fatal("expected CryptoConfig error in mock mode")
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}
