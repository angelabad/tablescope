package main

import (
	"bytes"
	"embed"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// assets holds the HTML templates and the static files (CSS, JS),
// embedded in the binary so it runs without any files next to it.
//
//go:embed templates static
var assets embed.FS

// tmpl holds every page template, parsed once at startup.
// Templates are named after their file, e.g. "index.html".
var tmpl = template.Must(template.ParseFS(assets, "templates/*.html"))

// server holds the state shared by the HTTP handlers.
// Every field is set by newServer and only read afterwards, and
// *slog.Logger is safe for concurrent use, so the server is safe
// for concurrent requests.
type server struct {
	table  *Table
	source string       // file name shown in the page header
	log    *slog.Logger // where handlers log errors; must not be nil
}

// newServer returns a server that serves the given table. source is
// the name shown in the page header, usually the base name of the CSV
// file; it is only displayed, never opened. logger receives the
// server's logs and must not be nil; tests that don't check the logs
// can pass slog.New(slog.DiscardHandler).
func newServer(t *Table, source string, logger *slog.Logger) *server {
	return &server{table: t, source: source, log: logger}
}

// routes returns the HTTP handler with every route registered,
// wrapped in the access log.
func (s *server) routes() http.Handler {
	router := http.NewServeMux()

	router.HandleFunc("GET /{$}", s.handleIndex) // {$} matches "/" only, anything else is a 404
	router.HandleFunc("GET /rows", s.handleRows)
	router.HandleFunc("GET /export", s.handleExport)
	router.Handle("GET /static/", http.FileServer(http.FS(assets)))

	return s.accessLog(router)
}

// handleIndex renders the full page: every row of the table plus the
// search box and the column filters and the file name in the header.
func (s *server) handleIndex(w http.ResponseWriter, _ *http.Request) {
	v := s.results(nil)
	v.Source = s.source

	s.render(w, "index.html", v)
}

// handleRows renders only the rows that match the query parameters,
// sorted as they ask, plus the row counter and the header row as
// out-of-band swaps.
func (s *server) handleRows(w http.ResponseWriter, r *http.Request) {
	s.render(w, "results.html", s.results(r.URL.Query()))
}

// handleExport sends the rows that the query parameters ask for as a
// CSV download, filtered and sorted like handleRows.
func (s *server) handleExport(w http.ResponseWriter, r *http.Request) {
	v := s.results(r.URL.Query())

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="tablescope.csv"`)

	t := &Table{Columns: v.Columns, Rows: v.Rows}
	if err := t.WriteCSV(w); err != nil {
		// Headers are already sent, so all we can do is log it
		// (usually the client closed the connection).
		s.log.Warn("writing response", "err", err)
	}
}

// results returns the view of the rows that q asks for: filtered
// and sorted.
func (s *server) results(q url.Values) view {
	f := filterFromQuery(q, s.table.Columns)
	order := sortFromQuery(q, s.table.Columns)

	rows := s.table.Filter(f).Sort(order)

	return view{
		Columns: rows.Columns,
		Rows:    rows.Rows,
		Matched: len(rows.Rows),
		Total:   len(s.table.Rows),
		Sort:    order,
		Export:  exportURL(q, order),
	}
}

// filterFromQuery builds a Filter from the query parameters: q is the
// global search, and f. followed by a column name filters that column
// with a case-insensitive substring match.
func filterFromQuery(q url.Values, columns []string) Filter {
	f := Filter{
		Query:    strings.TrimSpace(q.Get("q")),
		Contains: make(map[string]string),
		Equals:   make(map[string]string),
	}

	for _, col := range columns {
		v := strings.TrimSpace(q.Get("f." + col))

		if v != "" {
			f.Contains[col] = v
		}
	}

	return f
}

// sortFromQuery builds a Sort from the query parameters: sort and dir
// hold the current order, and by is the column header that was clicked.
// Clicking the column that is sorted ascending sorts it descending;
// clicking any other column, or the same one again, sorts it ascending.
// It returns the zero Sort if the column doesn't exist.
func sortFromQuery(q url.Values, columns []string) Sort {
	s := Sort{
		Column: q.Get("sort"),
		Desc:   q.Get("dir") == "desc",
	}

	if by := q.Get("by"); by != "" {
		if by == s.Column && !s.Desc {
			s.Desc = true
		} else {
			s = Sort{Column: by}
		}
	}

	if !slices.Contains(columns, s.Column) {
		return Sort{}
	}

	return s
}

// exportURL returns the URL that downloads as CSV the rows that q asks
// for. It replaces sort, dir and by with the resolved order, so the
// export doesn't toggle it again, and drops the empty parameters.
func exportURL(q url.Values, order Sort) string {
	v := url.Values{}

	for k, vals := range q {
		if k == "by" || k == "sort" || k == "dir" || q.Get(k) == "" {
			continue
		}

		v[k] = vals
	}

	if order.Column != "" {
		dir := "asc"
		if order.Desc {
			dir = "desc"
		}

		v.Set("sort", order.Column)
		v.Set("dir", dir)
	}

	if len(v) == 0 {
		return "/export"
	}

	return "/export?" + v.Encode()
}

// view is the data passed to the templates.
type view struct {
	Columns []string
	Rows    [][]string
	Matched int    // rows that match the filters
	Total   int    // rows before filtering
	Sort    Sort   // active sort order; the zero value means CSV order
	Export  string // URL that downloads the rows as CSV
	Source  string // file name shown in the header; only the full page uses it
}

// render executes the named template with data and writes it to w.
// The output is buffered first, so a template error replies with a
// clean 500 instead of a half-written page with a 200 status.
// Template errors are logged at Error level and write errors at Warn.
func (s *server) render(w http.ResponseWriter, name string, data any) {
	var buf bytes.Buffer

	if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		s.log.Error("rendering template", "template", name, "err", err)
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, err := w.Write(buf.Bytes())
	if err != nil {
		// Headers are already sent, so all we can do is log it
		// (usually the client closed the connection).
		s.log.Warn("writing response", "err", err)
	}
}
