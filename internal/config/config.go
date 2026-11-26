package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

const (
	defaultHost          = "127.0.0.1"
	defaultPort          = 8080
	defaultAppEnv        = "local"
	defaultLogLevel      = "INFO"
	defaultLocalModel    = "ollama_chat/qwen3.5:9b"
	defaultOllamaBaseURL = "http://localhost:11434"
)

type Config struct {
	Host            string
	Port            int
	AppEnv          string
	Project         string
	Location        string
	GeminiModel     string
	DatabaseURL     string
	LogLevel        string
	UseLocalModel   bool
	LocalModel      string
	OllamaBaseURL   string
	LocalModelThink bool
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
	ollamaBaseURL := strings.TrimSpace(getenv("OLLAMA_BASE_URL"))
	if ollamaBaseURL == "" {
		ollamaBaseURL = defaultOllamaBaseURL
	}

	var localModelThink bool
	if useLocalModel {
		thinkValue, err := required(getenv, "LOCAL_MODEL_THINK")
		if err != nil {
			return Config{}, err
		}
		localModelThink = strings.EqualFold(thinkValue, "true")
	}

	return Config{
		Host:            host,
		Port:            port,
		AppEnv:          appEnv,
		Project:         project,
		Location:        location,
		GeminiModel:     model,
		DatabaseURL:     strings.TrimSpace(getenv("DATABASE_URL")),
		LogLevel:        logLevel,
		UseLocalModel:   useLocalModel,
		LocalModel:      localModel,
		OllamaBaseURL:   ollamaBaseURL,
		LocalModelThink: localModelThink,
	}, nil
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
