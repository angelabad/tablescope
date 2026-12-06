package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"testing"
)

// discardLogger returns a logger that drops every record, for tests
// that don't check the logs and shouldn't print them.
func discardLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

// newBufferLogger returns a logger that writes JSON lines to the
// returned buffer, enabled from level up.
func newBufferLogger(level slog.Level) (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer

	h := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: level})

	return slog.New(h), &buf
}

// logLines decodes every line written by a newBufferLogger logger.
// It fails the test if a line is not a JSON object.
func logLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	var lines []map[string]any

	sc := bufio.NewScanner(bytes.NewReader(buf.Bytes()))
	for sc.Scan() {
		var line map[string]any
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatalf("log line %q is not JSON: %v", sc.Text(), err)
		}

		lines = append(lines, line)
	}

	if err := sc.Err(); err != nil {
		t.Fatalf("reading log lines: %v", err)
	}

	return lines
}

func TestNewLogger(t *testing.T) {
	tests := []struct {
		format string
		check  func(t *testing.T, buf *bytes.Buffer)
	}{
		{"text", func(t *testing.T, buf *bytes.Buffer) {
			t.Helper()

			out := buf.String()
			for _, want := range []string{"level=INFO", "msg=hello", "k=v"} {
				if !strings.Contains(out, want) {
					t.Errorf("output %q does not contain %q", out, want)
				}
			}
		}},
		{"json", func(t *testing.T, buf *bytes.Buffer) {
			t.Helper()

			lines := logLines(t, buf)
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
			}

			line := lines[0]
			if line["level"] != "INFO" || line["msg"] != "hello" || line["k"] != "v" {
				t.Errorf("line = %v, want level=INFO msg=hello k=v", line)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.format, func(t *testing.T) {
			var buf bytes.Buffer

			logger, err := newLogger(&buf, slog.LevelInfo, tt.format)
			if err != nil {
				t.Fatalf("newLogger: %v", err)
			}

			logger.Info("hello", "k", "v")
			tt.check(t, &buf)
		})
	}
}

func TestNewLoggerLevel(t *testing.T) {
	levels := []slog.Level{slog.LevelDebug, slog.LevelInfo, slog.LevelWarn, slog.LevelError}

	for _, minLevel := range levels {
		t.Run(minLevel.String(), func(t *testing.T) {
			logger, err := newLogger(io.Discard, minLevel, "text")
			if err != nil {
				t.Fatalf("newLogger: %v", err)
			}

			for _, l := range levels {
				if got, want := logger.Enabled(t.Context(), l), l >= minLevel; got != want {
					t.Errorf("Enabled(%v) = %v, want %v", l, got, want)
				}
			}
		})
	}
}

func TestNewLoggerInvalidFormat(t *testing.T) {
	for _, format := range []string{"xml", "", "JSON"} {
		t.Run(format, func(t *testing.T) {
			var buf bytes.Buffer

			logger, err := newLogger(&buf, slog.LevelInfo, format)
			if err == nil {
				t.Fatal("newLogger returned no error")
			}
			if logger != nil {
				t.Error("newLogger returned a logger along with the error")
			}
			if buf.Len() != 0 {
				t.Errorf("newLogger wrote %q", buf.String())
			}
		})
	}
}
