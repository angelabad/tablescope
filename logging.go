package main

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

// newLogger returns a logger that writes to w the records at level
// or above. format is "text", for reading in a terminal, or "json",
// one object per line for a log aggregator. Any other format is an
// error and the returned logger is nil.
func newLogger(w io.Writer, level slog.Level, format string) (*slog.Logger, error) {
	opts := &slog.HandlerOptions{Level: level}

	switch format {
	case "text":
		return slog.New(slog.NewTextHandler(w, opts)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(w, opts)), nil
	default:
		return nil, fmt.Errorf("unknown log format %q (want text or json)", format)
	}
}

// statusWriter wraps an http.ResponseWriter to record the status code
// and the number of body bytes that a handler writes, for the access
// log. It implements Unwrap so that http.ResponseController can still
// reach the wrapped writer's Flush, SetWriteDeadline and so on.
type statusWriter struct {
	http.ResponseWriter
	status      int  // status sent to the client; must start as 200
	bytes       int  // body bytes written by the handler
	wroteHeader bool // whether the status has been sent
}

// WriteHeader records the first status code and passes every call on,
// so net/http still reports a superfluous WriteHeader call.
func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}

	w.ResponseWriter.WriteHeader(code)
}

// Write counts the bytes that reach the wrapped writer. A Write
// before any WriteHeader sends a 200, so later status codes are not
// recorded.
func (w *statusWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true

	n, err := w.ResponseWriter.Write(b)
	w.bytes += n

	return n, err
}

// Unwrap returns the wrapped ResponseWriter, for http.ResponseController.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// accessLevel returns the level at which a request is logged:
// Error for 5xx responses, Warn for 4xx, Debug for static files
// and Info for everything else. The status wins over the path, so
// a missing static file is still a warning.
func accessLevel(path string, status int) slog.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return slog.LevelError
	case status >= http.StatusBadRequest:
		return slog.LevelWarn
	case strings.HasPrefix(path, "/static/"):
		return slog.LevelDebug
	}

	return slog.LevelInfo
}

// accessLog wraps next to log one line per request when it ends:
// method, path, status, body bytes, duration, whether htmx sent it
// and the client address. The level comes from accessLevel. The
// query string is only logged at Debug level, since it carries the
// user's searches and filters.
func (s *server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		start := time.Now()

		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)

		level := accessLevel(r.URL.Path, sw.status)

		if !s.log.Enabled(ctx, level) {
			return
		}

		attrs := []slog.Attr{
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", sw.status),
			slog.Int("bytes", sw.bytes),
			slog.Duration("duration", time.Since(start)),
			slog.Bool("htmx", r.Header.Get("HX-Request") == "true"),
			slog.String("remote", r.RemoteAddr),
		}

		if r.URL.RawQuery != "" && s.log.Enabled(ctx, slog.LevelDebug) {
			attrs = append(attrs, slog.String("query", r.URL.RawQuery))
		}

		s.log.LogAttrs(ctx, level, "request", attrs...)
	})
}
