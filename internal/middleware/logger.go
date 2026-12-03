package middleware

import (
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
)

func Register(router *gin.Engine) {
	router.Use(requestLogger(), gin.Recovery())
}

func requestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now()
		path := c.Request.URL.Path

		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"method", c.Request.Method,
			"path", path,
			"status", status,
			"latency_ms", time.Since(startedAt).Milliseconds(),
			"client_ip", c.ClientIP(),
		}
		if status >= 500 {
			slog.Error("HTTP request completed", attrs...)
		} else if status >= 400 {
			slog.Warn("HTTP request completed", attrs...)
		} else {
			slog.Info("HTTP request completed", attrs...)
		}
	}
}
