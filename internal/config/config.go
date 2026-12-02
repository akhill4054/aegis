package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

const (
	defaultHost                = "127.0.0.1"
	defaultPort                = 8080
	defaultAppEnv              = "local"
	defaultLogLevel            = "INFO"
	defaultLocalModel          = "ollama_chat/qwen3.5:9b"
	defaultDLPMode             = "cloud"
	defaultEmbeddingProvider   = "ollama"
	defaultEmbeddingDimensions = 768
	defaultPolicyMaxDistance   = 0.50
)

type Config struct {
	FirebaseProject        string
	OllamaChatBaseURL      string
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
}

func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("load .env: %w", err)
	}
	return load(os.Getenv)
}

func load(getenv func(string) string) (Config, error) {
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

	project, err := required(getenv, "GOOGLE_CLOUD_PROJECT")
	if err != nil {
		return Config{}, err
	}
	location, err := required(getenv, "GOOGLE_CLOUD_LOCATION")
	if err != nil {
		return Config{}, err
	}
	model, err := required(getenv, "GEMINI_MODEL")
	if err != nil {
		return Config{}, err
	}

	appEnv := strings.ToLower(strings.TrimSpace(getenv("APP_ENV")))
	if appEnv == "" {
		appEnv = defaultAppEnv
	}

	logLevel := strings.ToUpper(strings.TrimSpace(getenv("LOG_LEVEL")))
	if logLevel == "" {
		logLevel = defaultLogLevel
	}

	useLocalModel := strings.EqualFold(strings.TrimSpace(getenv("USE_LOCAL_MODEL")), "true")
	localModel := strings.TrimSpace(getenv("LOCAL_MODEL"))
	if localModel == "" {
		localModel = defaultLocalModel
	}
	ollamaBaseURL, err := required(getenv, "OLLAMA_BASE_URL")
	if err != nil {
		return Config{}, err
	}

	var localModelThink bool
	if useLocalModel {
		thinkValue, err := required(getenv, "LOCAL_MODEL_THINK")
		if err != nil {
			return Config{}, err
		}
		localModelThink = strings.EqualFold(thinkValue, "true")
	}

	dlpMode := strings.ToLower(strings.TrimSpace(getenv("DLP_MODE")))
	if dlpMode == "" {
		dlpMode = defaultDLPMode
	}

	embeddingProvider := strings.ToLower(strings.TrimSpace(getenv("EMBEDDING_PROVIDER")))
	if embeddingProvider == "" {
		embeddingProvider = defaultEmbeddingProvider
	}
	if embeddingProvider != "ollama" {
		return Config{}, fmt.Errorf("unsupported EMBEDDING_PROVIDER %q (only \"ollama\" is supported)", embeddingProvider)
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
		OllamaChatBaseURL:      strings.TrimSpace(getenv("OLLAMA_CHAT_BASE_URL")),
		AuditStoreRaw:          auditRaw,
		ADKAutoMigrate:         migrate,
		DatabaseStartupTimeout: timeout,
		Host:                   host,
		Port:                   port,
		AppEnv:                 appEnv,
		Project:                project,
		Location:               location,
		GeminiModel:            model,
		DatabaseURL:            strings.TrimSpace(getenv("DATABASE_URL")),
		LogLevel:               logLevel,
		UseLocalModel:          useLocalModel,
		LocalModel:             localModel,
		OllamaBaseURL:          ollamaBaseURL,
		LocalModelThink:        localModelThink,
		DLPMode:                dlpMode,
		DLPKeyName:             strings.TrimSpace(getenv("DLP_KEY_NAME")),
		DLPWrappedKey:          strings.TrimSpace(getenv("DLP_WRAPPED_KEY")),
		EmbeddingProvider:      embeddingProvider,
		EmbeddingModel:         embeddingModel,
		EmbeddingDimensions:    embeddingDimensions,
		PolicyMaxDistance:      policyMaxDistance,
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
