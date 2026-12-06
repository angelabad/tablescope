package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

func TestStatusWriter(t *testing.T) {
	tests := []struct {
		name       string
		write      func(w http.ResponseWriter)
		wantStatus int
		wantBytes  int
	}{
		{
			name:       "nothing written",
			write:      func(http.ResponseWriter) {},
			wantStatus: http.StatusOK,
			wantBytes:  0,
		},
		{
			name: "body only",
			write: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte("hello"))
			},
			wantStatus: http.StatusOK,
			wantBytes:  5,
		},
		{
			name: "status and body",
			write: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte("not "))
				_, _ = w.Write([]byte("found"))
			},
			wantStatus: http.StatusNotFound,
			wantBytes:  9,
		},
		{
			name: "status twice keeps the first",
			write: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusCreated)
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantStatus: http.StatusCreated,
			wantBytes:  0,
		},
		{
			name: "status after body is ignored",
			write: func(w http.ResponseWriter) {
				_, _ = w.Write([]byte("hello"))
				w.WriteHeader(http.StatusInternalServerError)
			},
			wantStatus: http.StatusOK,
			wantBytes:  5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			sw := &statusWriter{ResponseWriter: rec, status: http.StatusOK}

			tt.write(sw)

			if sw.status != tt.wantStatus {
				t.Errorf("status = %d, want %d", sw.status, tt.wantStatus)
			}
			if sw.bytes != tt.wantBytes {
				t.Errorf("bytes = %d, want %d", sw.bytes, tt.wantBytes)
			}

			// What is logged must match what the client gets.
			if rec.Code != tt.wantStatus {
				t.Errorf("recorded status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if rec.Body.Len() != tt.wantBytes {
				t.Errorf("recorded body has %d bytes, want %d", rec.Body.Len(), tt.wantBytes)
			}
		})
	}
}

func TestStatusWriterUnwrap(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := &statusWriter{ResponseWriter: rec, status: http.StatusOK}

	if got := sw.Unwrap(); got != rec {
		t.Errorf("Unwrap() = %v, want the wrapped ResponseWriter", got)
	}

	// statusWriter has no Flush method: ResponseController finds the
	// recorder's through Unwrap.
	if err := http.NewResponseController(sw).Flush(); err != nil {
		t.Errorf("Flush through ResponseController: %v", err)
	}
	if !rec.Flushed {
		t.Error("the wrapped ResponseWriter was not flushed")
	}
}

func TestAccessLevel(t *testing.T) {
	tests := []struct {
		path   string
		status int
		want   slog.Level
	}{
		{"/", http.StatusOK, slog.LevelInfo},
		{"/rows", http.StatusOK, slog.LevelInfo},
		{"/export", http.StatusOK, slog.LevelInfo},
		{"/static/app.css", http.StatusOK, slog.LevelDebug},
		{"/static/app.css", http.StatusNotModified, slog.LevelDebug},
		{"/static/missing.js", http.StatusNotFound, slog.LevelWarn}, // 4xx beats /static/
		{"/nope", http.StatusNotFound, slog.LevelWarn},
		{"/", http.StatusMethodNotAllowed, slog.LevelWarn},
		{"/rows", http.StatusInternalServerError, slog.LevelError},
		{"/static/app.css", http.StatusInternalServerError, slog.LevelError}, // 5xx beats /static/
		{"/staticx", http.StatusOK, slog.LevelInfo},                          // only the /static/ directory
	}

	for _, tt := range tests {
		if got := accessLevel(tt.path, tt.status); got != tt.want {
			t.Errorf("accessLevel(%q, %d) = %v, want %v", tt.path, tt.status, got, tt.want)
		}
	}
}

// serveLogged sends req through the access log middleware wrapped
// around h, with a logger enabled from level up, and returns the
// decoded log lines.
func serveLogged(t *testing.T, level slog.Level, h http.Handler, req *http.Request) []map[string]any {
	t.Helper()

	logger, buf := newBufferLogger(level)
	s := newServer(newTestTable(), "test.csv", logger)

	s.accessLog(h).ServeHTTP(httptest.NewRecorder(), req)

	return logLines(t, buf)
}

// createdHandler replies 201 with a 5-byte body.
var createdHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusCreated)
	_, _ = w.Write([]byte("hello"))
})

func TestAccessLog(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/rows?q=secret", http.NoBody)
	req.Header.Set("HX-Request", "true")

	lines := serveLogged(t, slog.LevelInfo, createdHandler, req)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
	}

	line := lines[0]

	// JSON numbers decode as float64.
	want := map[string]any{
		"level":  "INFO",
		"msg":    "request",
		"method": "GET",
		"path":   "/rows",
		"status": float64(http.StatusCreated),
		"bytes":  float64(5),
		"htmx":   true,
		"remote": "192.0.2.1:1234", // set by httptest.NewRequestWithContext
	}
	for k, v := range want {
		if line[k] != v {
			t.Errorf("%s = %v (%T), want %v (%T)", k, line[k], line[k], v, v)
		}
	}

	if d, ok := line["duration"].(float64); !ok || d < 0 {
		t.Errorf("duration = %v, want a non-negative number of nanoseconds", line["duration"])
	}
	if q, ok := line["query"]; ok {
		t.Errorf("query = %v logged at Info level; it may hold user data", q)
	}
}

func TestAccessLogNotHTMX(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)

	lines := serveLogged(t, slog.LevelInfo, createdHandler, req)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
	}
	if lines[0]["htmx"] != false {
		t.Errorf("htmx = %v, want false", lines[0]["htmx"])
	}
}

func TestAccessLogQueryAtDebug(t *testing.T) {
	tests := []struct {
		target    string
		wantQuery any // nil means the key must be absent
	}{
		{"/rows?q=secret&f.rama=dev", "q=secret&f.rama=dev"},
		{"/rows", nil},
	}

	for _, tt := range tests {
		t.Run(tt.target, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tt.target, http.NoBody)

			lines := serveLogged(t, slog.LevelDebug, createdHandler, req)
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
			}

			got, ok := lines[0]["query"]
			if tt.wantQuery == nil {
				if ok {
					t.Errorf("query = %v, want no query key", got)
				}
				return
			}
			if got != tt.wantQuery {
				t.Errorf("query = %v, want %v", got, tt.wantQuery)
			}
		})
	}
}

func TestAccessLogSkipsDisabledLevels(t *testing.T) {
	css := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("body {}"))
	})
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/app.css", http.NoBody)

	if lines := serveLogged(t, slog.LevelInfo, css, req); len(lines) != 0 {
		t.Errorf("got %d log lines at Info level for /static/, want 0: %v", len(lines), lines)
	}
}

func TestRoutesLogRequests(t *testing.T) {
	logger, buf := newBufferLogger(slog.LevelInfo)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/nope", http.NoBody)

	newServer(newTestTable(), "test.csv", logger).routes().ServeHTTP(httptest.NewRecorder(), req)

	lines := logLines(t, buf)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %v", len(lines), lines)
	}
	if lines[0]["level"] != "WARN" || lines[0]["status"] != float64(http.StatusNotFound) {
		t.Errorf("line = %v, want level=WARN status=404", lines[0])
	}
}
