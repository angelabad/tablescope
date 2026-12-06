// Tablescope loads a CSV file and serves it on a web page
// with search, filters and sorting.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

var (
	csvPath = flag.String("csv", "", "CSV file to load (required)")
	addr    = flag.String("addr", ":8080", "TCP address to listen on")
)

func main() {
	flag.Parse()
	if *csvPath == "" {
		flag.Usage()
		os.Exit(2)
	}

	// Text to stderr at Info level until the -log-level and
	// -log-format flags exist. SetDefault also routes the log
	// package and slog's top-level functions through it.
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	slog.SetDefault(logger)

	table, err := LoadCSV(*csvPath)
	if err != nil {
		logger.Error("loading CSV", "file", *csvPath, "err", err)
		os.Exit(1)
	}

	logger.Info("loaded CSV", "file", *csvPath, "rows", len(table.Rows), "columns", table.Columns)

	// net/http logs recovered panics and connection errors here;
	// without it they would go through the default logger at Info.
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
