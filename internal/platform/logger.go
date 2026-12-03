package platform

import (
	"log/slog"
	"os"
	"strings"
)

// SetupLogging configures and installs the default structured logger.
// When jsonLogs is true, logs are emitted as JSON; otherwise text output is used.
func SetupLogging(levelStr string, jsonLogs bool) *slog.Logger {
	level := parseLogLevel(levelStr)
	opts := &slog.HandlerOptions{
		AddSource: true,
		Level:     level,
	}

	var handler slog.Handler
	if jsonLogs {
		handler = slog.NewJSONHandler(os.Stdout, opts)
	} else {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}

	logger := slog.New(handler)
	slog.SetDefault(logger)
	return logger
}

// UseJSONLogs reports whether structured JSON logs should be emitted for appEnv.
// Local and development environments use human-readable text output; all other
// environments (staging, prod, production, etc.) emit JSON logs.
func UseJSONLogs(appEnv string) bool {
	switch strings.ToLower(strings.TrimSpace(appEnv)) {
	case "", "local", "dev", "development":
		return false
	default:
		return true
	}
}

func parseLogLevel(levelStr string) slog.Level {
	switch strings.ToUpper(strings.TrimSpace(levelStr)) {
	case "DEBUG":
		return slog.LevelDebug
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
