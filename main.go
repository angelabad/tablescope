// Tablescope loads a CSV file and serves it on a web page
// with search, filters and sorting.
package main

import (
	"flag"
	"log"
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

	table, err := LoadCSV(*csvPath)
	if err != nil {
		log.Fatalf("loading CSV: %v", err)
	}

	log.Printf("loaded %d rows, columns: %q", len(table.Rows), table.Columns)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           newServer(table, filepath.Base(*csvPath)).routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("listening on %s", *addr)
	log.Fatal(srv.ListenAndServe())
}
