// Tablescope loads a CSV file and serves it on a web page
// with search, filters and sorting.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var (
	csvPath   = flag.String("csv", "", "CSV file to load (required)")
	addr      = flag.String("addr", ":8080", "TCP address to listen on")
	logFormat = flag.String("log-format", "text", "log format: text or json")
)

func main() {
	var logLevel slog.Level
	var separator rune

	flag.TextVar(&logLevel, "log-level", slog.LevelInfo, "minimum log level: debug, info, warn or error")
	flag.Func("separator", `field separator: one character or "tab" (default: detect from the header)`, func(s string) error {
		var err error
		separator, err = parseSeparator(s)
		return err
	})
	flag.Parse()
	if *csvPath == "" {
		flag.Usage()
		os.Exit(2)
	}

	logger, err := newLogger(os.Stderr, logLevel, *logFormat)
	if err != nil {
		fmt.Fprintf(os.Stderr, "-log-format: %v\n", err)
		flag.Usage()
		os.Exit(2)
	}

	// SetDefault also routes the log package and slog's top-level
	// functions through logger.
	slog.SetDefault(logger)

	table, info, err := LoadCSV(*csvPath, CSVOptions{Separator: separator})
	if err != nil {
		logger.Error("loading CSV", "file", *csvPath, "err", err)
		os.Exit(1)
	}

	logger.Info("loaded CSV",
		"file", *csvPath,
		"rows", len(table.Rows),
		"columns", table.Columns,
		"separator", string(info.Separator),
		"bom", info.BOM,
	)

	// ErrorLog: net/http logs recovered panics and connection errors
	// there; without it they would go through the default logger at Info.
	srv := &http.Server{
		Addr:              *addr,
		Handler:           newServer(table, filepath.Base(*csvPath), logger).routes(),
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	logger.Info("listening", "addr", *addr)
	err = srv.ListenAndServe()
	if err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
