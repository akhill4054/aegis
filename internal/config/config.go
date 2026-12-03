package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultHost                  = "127.0.0.1"
	defaultPort                  = 8080
	defaultAppEnv                = "local"
	defaultLogLevel              = "INFO"
	defaultLocalModel            = "ollama_chat/qwen3.5:9b"
	defaultDLPMode               = "cloud"
	ProviderOllama               = "ollama"
	ProviderVertexAI             = "vertex_ai"
	defaultEmbeddingDimensions   = 768
	defaultPolicyMinTermCoverage = 0.30
	defaultPolicyMaxDistance     = 0.50
)

type Config struct {
	FirebaseProject        string
	OllamaChatBaseURL      string
	OllamaEmbeddingBaseURL string
	LLMProvider            string
	EmbeddingLocation      string
	AuditStoreRaw          bool
	ADKAutoMigrate         bool
	DatabaseStartupTimeout time.Duration
	Host                   string
	Port                   int
	AppEnv                 string
	Project                string
	Location               string
	GeminiModel            string
	DatabaseURL            string
	LogLevel               string
	DebugVertexInput       bool
	UseLocalModel          bool
	LocalModel             string
	OllamaBaseURL          string
	LocalModelThink        bool
	DLPMode                string
	DLPKeyName             string
	DLPWrappedKey          string
	EmbeddingProvider      string
	EmbeddingModel         string
	EmbeddingDimensions    int
	PolicyMaxDistance      float64
	PolicyMinTermCoverage  float64
}

func loadEnv() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	return nil
}

func Load() (Config, error) {
	if err := loadEnv(); err != nil {
		return Config{}, err
	}
	return load(os.Getenv)
}

// LoadForEmbeddings skips chat and Firebase requirements for ingestion and evaluation.
func LoadForEmbeddings() (Config, error) {
	if err := loadEnv(); err != nil {
		return Config{}, err
	}
	return loadShared(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
	cfg, err := loadShared(getenv)
	if err != nil {
		return Config{}, err
	}
	if cfg.Project == "" {
		return Config{}, fmt.Errorf("GOOGLE_CLOUD_PROJECT is required")
	}

	cfg.LLMProvider = strings.ToLower(strings.TrimSpace(getenv("LLM_PROVIDER")))
	if cfg.LLMProvider == "" {
		cfg.LLMProvider = ProviderVertexAI
		if strings.EqualFold(strings.TrimSpace(getenv("USE_LOCAL_MODEL")), "true") {
			cfg.LLMProvider = ProviderOllama
		}
	}
	cfg.UseLocalModel = cfg.LLMProvider == ProviderOllama
	cfg.GeminiModel = strings.TrimSpace(getenv("GEMINI_MODEL"))
	cfg.LocalModel = strings.TrimSpace(getenv("LOCAL_MODEL"))
	if cfg.LocalModel == "" {
		cfg.LocalModel = defaultLocalModel
	}

	switch cfg.LLMProvider {
	case ProviderVertexAI:
		if cfg.Location == "" {
			return Config{}, fmt.Errorf("GOOGLE_CLOUD_LOCATION is required for Vertex AI chat")
		}
		if cfg.GeminiModel == "" {
			return Config{}, fmt.Errorf("GEMINI_MODEL is required for Vertex AI chat")
		}
	case ProviderOllama:
		cfg.OllamaChatBaseURL, err = ollamaEndpoint(getenv, "OLLAMA_CHAT_BASE_URL", cfg.OllamaBaseURL)
		if err != nil {
			return Config{}, err
		}
		thinkValue, err := required(getenv, "LOCAL_MODEL_THINK")
		if err != nil {
			return Config{}, err
		}
		cfg.LocalModelThink = strings.EqualFold(thinkValue, "true")
	default:
		return Config{}, fmt.Errorf("LLM_PROVIDER must be vertex_ai or ollama")
	}
	return cfg, nil
}

func ollamaEndpoint(getenv func(string) string, name, fallback string) (string, error) {
	value := strings.TrimSpace(getenv(name))
	if value == "" {
		value = fallback
	}
	if value == "" {
		return "", fmt.Errorf("%s or OLLAMA_BASE_URL is required", name)
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%s or OLLAMA_BASE_URL must be an HTTP(S) base URL without credentials, query or fragment", name)
	}
	return value, nil
}

func loadShared(getenv func(string) string) (Config, error) {
	host := strings.TrimSpace(getenv("HOST"))
	if host == "" {
		host = defaultHost
	}

	port := defaultPort
	if value := strings.TrimSpace(getenv("PORT")); value != "" {
		parsedPort, err := strconv.Atoi(value)
		if err != nil || parsedPort < 1 || parsedPort > 65535 {
			return Config{}, fmt.Errorf("PORT must be an integer between 1 and 65535")
		}
		port = parsedPort
	}

	project := strings.TrimSpace(getenv("GOOGLE_CLOUD_PROJECT"))
	location := strings.TrimSpace(getenv("GOOGLE_CLOUD_LOCATION"))
	embeddingLocation := strings.TrimSpace(getenv("EMBEDDING_LOCATION"))
	if embeddingLocation == "" {
		embeddingLocation = location
	}

	appEnv := strings.ToLower(strings.TrimSpace(getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = defaultAppEnv
	}

	logLevel := strings.ToUpper(strings.TrimSpace(getenv("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = defaultLogLevel
	}

	ollamaBaseURL := strings.TrimSpace(getenv("OLLAMA_BASE_URL"))

	dlpMode := strings.ToLower(strings.TrimSpace(getenv("DLP_MODE")))
	if dlpMode == "" {
		dlpMode = defaultDLPMode
	}

	embeddingProvider := strings.ToLower(strings.TrimSpace(getenv("EMBEDDING_PROVIDER")))
	var embeddingURL string
	switch embeddingProvider {
	case "", ProviderOllama:
		embeddingProvider = ProviderOllama
		endpoint, err := ollamaEndpoint(getenv, "OLLAMA_EMBEDDING_BASE_URL", ollamaBaseURL)
		if err != nil {
			return Config{}, err
		}
		embeddingURL = endpoint
	case ProviderVertexAI, "vertex-ai":
		embeddingProvider = ProviderVertexAI
		if project == "" || embeddingLocation == "" {
			return Config{}, fmt.Errorf("Vertex embeddings require GOOGLE_CLOUD_PROJECT and EMBEDDING_LOCATION or GOOGLE_CLOUD_LOCATION")
		}
	default:
		return Config{}, fmt.Errorf("unsupported EMBEDDING_PROVIDER (expected ollama or vertex_ai)")
	}

	embeddingModel, err := required(getenv, "EMBEDDING_MODEL")
	if err != nil {
		return Config{}, err
	}

	embeddingDimensions := defaultEmbeddingDimensions
	if value := strings.TrimSpace(getenv("EMBEDDING_DIMENSIONS")); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed <= 0 {
			return Config{}, fmt.Errorf("EMBEDDING_DIMENSIONS must be a positive integer")
		}
		embeddingDimensions = parsed
	}

	policyMaxDistance := defaultPolicyMaxDistance
	if value := strings.TrimSpace(getenv("POLICY_MAX_DISTANCE")); value != "" {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || parsed < 0 {
			return Config{}, fmt.Errorf("POLICY_MAX_DISTANCE must be a non-negative number")
		}
		policyMaxDistance = parsed
	}

	minCoverage := defaultPolicyMinTermCoverage
	if value := strings.TrimSpace(getenv("POLICY_MIN_TERM_COVERAGE")); value != "" {
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil || !(parsed >= 0 && parsed <= 1) {
			return Config{}, fmt.Errorf("POLICY_MIN_TERM_COVERAGE must be between 0 and 1")
		}
		minCoverage = parsed
	}

	auditRaw, err := defaultTrue(getenv, "AUDIT_STORE_RAW")
	if err != nil {
		return Config{}, err
	}
	migrate, err := defaultTrue(getenv, "ADK_AUTO_MIGRATE")
	if err != nil {
		return Config{}, err
	}
	var timeout time.Duration
	if value := strings.TrimSpace(getenv("DATABASE_STARTUP_TIMEOUT_SECONDS")); value != "" {
		seconds, err := strconv.Atoi(value)
		if err != nil || seconds < 0 || seconds > 90 {
			return Config{}, fmt.Errorf("DATABASE_STARTUP_TIMEOUT_SECONDS must be an integer between 0 and 90")
		}
		timeout = time.Duration(seconds) * time.Second
	}
	firebaseProject := strings.TrimSpace(getenv("FIREBASE_PROJECT_ID"))
	if firebaseProject == "" {
		firebaseProject = project
	}

	return Config{
		FirebaseProject:        firebaseProject,
		AuditStoreRaw:          auditRaw,
		ADKAutoMigrate:         migrate,
		DatabaseStartupTimeout: timeout,
		Host:                   host,
		Port:                   port,
		AppEnv:                 appEnv,
		Project:                project,
		Location:               location,
		DatabaseURL:            strings.TrimSpace(getenv("DATABASE_URL")),
		LogLevel:               logLevel,
		DebugVertexInput:       appEnv == "local" && strings.EqualFold(strings.TrimSpace(getenv("DEBUG_VERTEX_INPUT")), "true"),
		OllamaBaseURL:          ollamaBaseURL,
		DLPMode:                dlpMode,
		DLPKeyName:             strings.TrimSpace(getenv("DLP_KEY_NAME")),
		DLPWrappedKey:          strings.TrimSpace(getenv("DLP_WRAPPED_KEY")),
		EmbeddingProvider:      embeddingProvider,
		EmbeddingLocation:      embeddingLocation,
		OllamaEmbeddingBaseURL: embeddingURL,
		EmbeddingModel:         embeddingModel,
		EmbeddingDimensions:    embeddingDimensions,
		PolicyMaxDistance:      policyMaxDistance,
		PolicyMinTermCoverage:  minCoverage,
	}, nil
}

func defaultTrue(getenv func(string) string, name string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(getenv(name))) {
	case "", "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", name)
	}
}

func required(getenv func(string) string, name string) (string, error) {
	value := strings.TrimSpace(getenv(name))
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func (c Config) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}
