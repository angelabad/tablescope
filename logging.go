package main

import (
	"fmt"
	"io"
	"log/slog"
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
