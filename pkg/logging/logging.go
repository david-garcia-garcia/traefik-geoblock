package logging

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// LevelTrace is below debug. Per-request ServeHTTP logs use this level.
const LevelTrace slog.Level = slog.LevelDebug - 4

// StdoutWriter writes log bytes to process stdout.
type StdoutWriter struct{}

func (w *StdoutWriter) Write(p []byte) (n int, err error) {
	return os.Stdout.Write(p)
}

// Trace logs at LevelTrace. No-op unless logLevel is trace.
func Trace(logger *slog.Logger, msg string, args ...any) {
	logger.Log(context.Background(), LevelTrace, msg, args...)
}

// Redact keeps the first two characters of s and replaces the rest with '*'.
func Redact(s string) string {
	r := []rune(s)
	if len(r) <= 2 {
		return s
	}
	return string(r[:2]) + strings.Repeat("*", len(r)-2)
}

func parseLevel(level string) (slog.Level, bool) {
	switch strings.ToLower(level) {
	case "trace":
		return LevelTrace, true
	case "debug":
		return slog.LevelDebug, true
	case "info":
		return slog.LevelInfo, true
	case "warn":
		return slog.LevelWarn, true
	case "error":
		return slog.LevelError, true
	default:
		return slog.LevelInfo, false
	}
}

func replaceLevelName(_ []string, a slog.Attr) slog.Attr {
	if a.Key != slog.LevelKey {
		return a
	}
	if lvl, ok := a.Value.Any().(slog.Level); ok && lvl == LevelTrace {
		a.Value = slog.StringValue("TRACE")
	}
	return a
}

func handlerOptions(level slog.Level) *slog.HandlerOptions {
	return &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: replaceLevelName,
	}
}

// newHandler creates a stdout handler: JSON when format is "json" (any case), otherwise text.
// It also returns the format in use.
func newHandler(level slog.Level, format string) (slog.Handler, string) {
	writer := &StdoutWriter{}
	if strings.ToLower(format) == "json" {
		return slog.NewJSONHandler(writer, handlerOptions(level)), "json"
	}
	return slog.NewTextHandler(writer, handlerOptions(level)), "text"
}

// NewBootstrap creates a slog logger for plugin setup from level and format.
func NewBootstrap(name, level, format string) *slog.Logger {
	logLevel, _ := parseLevel(level)
	handler, _ := newHandler(logLevel, format)
	return slog.New(handler).With("plugin", name)
}

// NewOwner creates a slog logger for a shared database wrapper from level and format.
// owner_plugin is the middleware that created the singleton; plugin is not set.
func NewOwner(name, level, format string) *slog.Logger {
	logLevel, _ := parseLevel(level)
	handler, _ := newHandler(logLevel, format)
	logger := slog.New(handler)
	if name == "" {
		return logger
	}
	return logger.With("owner_plugin", name)
}

// New creates a stdout slog logger from level and format.
func New(name, level, format string, bootstrap *slog.Logger) *slog.Logger {
	logLevel, ok := parseLevel(level)
	if !ok && level != "" {
		bootstrap.Warn("Unknown log level", "level", level)
	}

	handler, usedFormat := newHandler(logLevel, format)

	if logLevel <= slog.LevelDebug {
		bootstrap.Debug(fmt.Sprintf("Logging to stdout with %s format at %s level", usedFormat, logLevel))
	}
	return slog.New(handler).With("plugin", name)
}
