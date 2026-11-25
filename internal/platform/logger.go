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
