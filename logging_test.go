package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"log/slog"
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
