package logger

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

// Logger — тонкая обёртка над log/slog, позволяющая остальным пакетам зависеть
// от узкого, проектного интерфейса, а не от slog напрямую.
type Logger struct {
	*slog.Logger
	close io.Closer
}

// New строит Logger, пишущий структурированный JSON в stdout. Уровень
// парсится без учёта регистра; неизвестные значения приводят к Info.
func New(level string) *Logger {
	l, _ := NewWithOutput(level, "stdout")
	return l
}

// NewWithOutput creates a logger writing to stdout or a file.
func NewWithOutput(level, output string) (*Logger, error) {
	var writer io.Writer = os.Stdout
	var closer io.Closer
	if strings.TrimSpace(output) != "" && !strings.EqualFold(output, "stdout") {
		file, err := os.OpenFile(output, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("open log file: %w", err)
		}
		writer = file
		closer = file
	}
	opts := &slog.HandlerOptions{
		Level: parseLevel(level),
	}
	handler := slog.NewJSONHandler(writer, opts)
	return &Logger{Logger: slog.New(handler), close: closer}, nil
}

// Close releases the log file, if one was configured.
func (l *Logger) Close() error {
	if l.close == nil {
		return nil
	}
	return l.close.Close()
}

func parseLevel(level string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	case "info", "":
		return slog.LevelInfo
	default:
		return slog.LevelInfo
	}
}

// Debug пишет сообщение с уровнем debug.
func (l *Logger) Debug(msg string, args ...any) {
	l.Logger.Debug(msg, args...)
}

// Info пишет сообщение с уровнем info.
func (l *Logger) Info(msg string, args ...any) {
	l.Logger.Info(msg, args...)
}

// Warn пишет сообщение с уровнем warn.
func (l *Logger) Warn(msg string, args ...any) {
	l.Logger.Warn(msg, args...)
}

// Error пишет сообщение с уровнем error.
func (l *Logger) Error(msg string, args ...any) {
	l.Logger.Error(msg, args...)
}
