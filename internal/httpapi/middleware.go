package httpapi

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

func GinSlogLogger(l *slog.Logger) gin.HandlerFunc {
	if l == nil {
		l = slog.Default()
	}

	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		latency := time.Since(start)

		status := c.Writer.Status()
		method := c.Request.Method
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}

		attrs := []slog.Attr{
			slog.String("method", method),
			slog.String("path", path),
			slog.Int("status", status),
			slog.String("client_ip", c.ClientIP()),
			slog.String("user_agent", c.Request.UserAgent()),
			slog.Int64("duration_ms", latency.Milliseconds()),
			slog.Int("bytes", c.Writer.Size()),
		}

		// Если gin.Errors не пустой — это важный сигнал для дебага
		if len(c.Errors) > 0 {
			attrs = append(attrs, slog.Int("gin_errors", len(c.Errors)))
		}

		// Уровень в зависимости от статус-кода
		switch {
		case status >= 500:
			l.Error("http request", attrsToArgs(attrs)...)
		case status >= 400:
			l.Warn("http request", attrsToArgs(attrs)...)
		default:
			l.Info("http request", attrsToArgs(attrs)...)
		}
	}
}

func GinRecovery(l *slog.Logger) gin.HandlerFunc {
	if l == nil {
		l = slog.Default()
	}

	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				l.Error("panic recovered",
					slog.Any("panic", r),
					slog.String("path", c.Request.URL.Path),
					slog.String("method", c.Request.Method),
				)
				c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{
					"error": "internal server error",
				})
			}
		}()
		c.Next()
	}
}

func attrsToArgs(attrs []slog.Attr) []any {
	out := make([]any, 0, len(attrs))
	for _, a := range attrs {
		out = append(out, a)
	}
	return out
}

var errBadRequest = errors.New("bad request")
