package logger

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug":   slog.LevelDebug,
		"DEBUG":   slog.LevelDebug,
		"info":    slog.LevelInfo,
		"":        slog.LevelInfo,
		"warn":    slog.LevelWarn,
		"warning": slog.LevelWarn,
		"error":   slog.LevelError,
		"bogus":   slog.LevelInfo,
	}
	for in, want := range cases {
		if got := parseLevel(in); got != want {
			t.Errorf("parseLevel(%q): want %v got %v", in, want, got)
		}
	}
}

// TestLogger_RespectsLevel проверяет, что записи ниже настроенного уровня
// отсекаются базовым slog-хендлером.
func TestLogger_RespectsLevel(t *testing.T) {
	var buf bytes.Buffer
	// Собираем Logger, пишущий в buf вместо stdout, подставив свежий хендлер;
	// New() сам по себе покрыт тестом ниже.
	l := &Logger{Logger: slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelWarn,
	}))}

	l.Info("should be dropped")
	l.Debug("should be dropped too")
	if buf.Len() != 0 {
		t.Fatalf("expected no output below warn, got %q", buf.String())
	}

	l.Warn("kept")
	if !strings.Contains(buf.String(), "kept") {
		t.Fatalf("warn line missing: %q", buf.String())
	}
	buf.Reset()

	l.Error("boom", "err", "some")
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("output is not valid JSON: %v (%s)", err, buf.String())
	}
	if rec["level"] != "ERROR" || rec["msg"] != "boom" || rec["err"] != "some" {
		t.Fatalf("unexpected record shape: %+v", rec)
	}
}

// TestNew_Sanity проверяет, что New("debug") возвращает рабочий Logger,
// пишущий в stdout (проверяем только отсутствие паники).
func TestNew_Sanity(t *testing.T) {
	l := New("debug")
	if l == nil {
		t.Fatal("New returned nil")
	}
	l.Debug("hello")
	l.Info("hello")
	l.Warn("hello")
	l.Error("hello")
}

func TestNewWithOutput_File(t *testing.T) {
	path := filepath.Join(t.TempDir(), "calendar.log")
	l, err := NewWithOutput("info", path)
	if err != nil {
		t.Fatalf("NewWithOutput: %v", err)
	}
	l.Info("written to file")
	if err := l.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if !strings.Contains(string(data), "written to file") {
		t.Fatalf("log file does not contain entry: %q", data)
	}
}
