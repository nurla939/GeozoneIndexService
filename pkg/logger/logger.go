package logger

import (
	"io"
	"log/slog"
	"os"
	"strings"
)

type Options struct {
	Level     string // debug|info|warn|error
	Format    string // json|text
	AddSource bool

	FileEnabled bool
	FilePath    string
}

func New(opts Options) (*slog.Logger, func() error, error) {
	level := parseLevel(opts.Level)

	var w io.Writer = os.Stdout
	var closers []func() error

	if opts.FileEnabled {
		path := opts.FilePath
		if path == "" {
			path = "app.log"
		}

		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
		if err != nil {
			return nil, nil, err
		}

		w = io.MultiWriter(os.Stdout, f)
		closers = append(closers, f.Close)
	}

	hopts := &slog.HandlerOptions{
		Level:     level,
		AddSource: opts.AddSource,
	}

	var h slog.Handler
	switch strings.ToLower(strings.TrimSpace(opts.Format)) {
	case "text":
		h = slog.NewTextHandler(w, hopts)
	default:
		h = slog.NewJSONHandler(w, hopts)
	}

	l := slog.New(h)

	closeFn := func() error {
		var first error
		for _, c := range closers {
			if err := c(); err != nil && first == nil {
				first = err
			}
		}
		return first
	}

	return l, closeFn, nil
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
