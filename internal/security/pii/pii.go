package pii

import (
	"context"
	"fmt"
	"strings"

	"cloud.google.com/go/dlp/apiv2/dlppb"

	"aegis/internal/config"
)

const (
	// SurrogateType is the custom surrogate infoType used for tokenized PII.
	SurrogateType = "PII_TOKEN"

	DLPModeCloud = "cloud"
	DLPModeMock  = "mock"
)

var productionEnvs = map[string]struct{}{
	"prod":       {},
	"production": {},
}

// DLPClient tokenizes and detokenizes sensitive values in text.
type DLPClient interface {
	Tokenize(ctx context.Context, text, interactionID string) (string, error)
	Detokenize(ctx context.Context, text, interactionID string) (string, error)
}

// PIIService routes PII tokenization/detokenization to Cloud DLP or the local mock client.
type PIIService struct {
	mode   string
	client DLPClient
}

// NewPIIService constructs a PIIService from application configuration.
func NewPIIService(ctx context.Context, cfg config.Config) (*PIIService, error) {
	mode, err := resolveDLPMode(cfg.DLPMode, cfg.AppEnv)
	if err != nil {
		return nil, err
	}

	var client DLPClient
	switch mode {
	case DLPModeCloud:
		client, err = NewCloudDLPClient(ctx, cfg)
		if err != nil {
			return nil, err
		}
	case DLPModeMock:
		client = NewMockDLPClient()
	}

	return &PIIService{
		mode:   mode,
		client: client,
	}, nil
}

// Mode returns the active DLP mode ("cloud" or "mock").
func (s *PIIService) Mode() string {
	return s.mode
}

// CryptoConfig returns the Cloud DLP crypto deterministic configuration.
// It returns an error when running in mock mode.
func (s *PIIService) CryptoConfig() (*dlppb.CryptoDeterministicConfig, error) {
	cloudClient, ok := s.client.(*CloudDLPClient)
	if !ok {
		return nil, fmt.Errorf("crypto_config is only available in cloud DLP mode")
	}
	return cloudClient.CryptoConfig(), nil
}

// Tokenize replaces PII in text with deterministic surrogate tokens.
func (s *PIIService) Tokenize(ctx context.Context, text, interactionID string) (string, error) {
	return s.client.Tokenize(ctx, text, interactionID)
}

// Detokenize restores original PII values from surrogate tokens in text.
func (s *PIIService) Detokenize(ctx context.Context, text, interactionID string) (string, error) {
	return s.client.Detokenize(ctx, text, interactionID)
}

// Close releases underlying client resources when supported.
func (s *PIIService) Close() error {
	if cloudClient, ok := s.client.(*CloudDLPClient); ok {
		return cloudClient.Close()
	}
	return nil
}

func resolveDLPMode(mode, appEnv string) (string, error) {
	resolved := strings.ToLower(strings.TrimSpace(mode))
	if resolved == "" {
		resolved = DLPModeCloud
	}
	if resolved != DLPModeCloud && resolved != DLPModeMock {
		return "", fmt.Errorf("invalid DLP_MODE %q: expected %q or %q", resolved, DLPModeCloud, DLPModeMock)
	}

	env := strings.ToLower(strings.TrimSpace(appEnv))
	if _, isProd := productionEnvs[env]; resolved == DLPModeMock && isProd {
		return "", fmt.Errorf("DLP_MODE=%q is not allowed in production", DLPModeMock)
	}

	return resolved, nil
}
