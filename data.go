package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"
)

// Table holds the CSV contents in memory.
type Table struct {
	Columns []string   // column names taken from the CSV header
	Rows    [][]string // each row has len(Columns) cells
}

// groupSeparator joins the values that Group merges into one cell.
const groupSeparator = ", "

// CSVOptions controls how ParseCSV reads a CSV.
// The zero value detects the separator from the header line.
type CSVOptions struct {
	Separator rune // field separator; 0 means detect it from the header
}

// CSVInfo reports what ParseCSV found while reading a CSV.
type CSVInfo struct {
	Separator rune // separator used, given in CSVOptions or detected
	BOM       bool // the file started with a UTF-8 byte order mark
}

// parseSeparator converts the text a user gives as field separator into
// a rune for CSVOptions.Separator. An empty string returns 0 (not set)
// and "tab" returns a tab. Anything else must be a single character that
// encoding/csv accepts as separator: not a quote, \r, \n or invalid UTF-8.
func parseSeparator(s string) (rune, error) {
	switch s {
	case "":
		return 0, nil
	case "tab":
		return '\t', nil
	}

	if utf8.RuneCountInString(s) != 1 {
		return 0, fmt.Errorf("%q is not a single character", s)
	}

	r, _ := utf8.DecodeRuneInString(s)
	if r == '"' || r == '\r' || r == '\n' || r == utf8.RuneError {
		return 0, fmt.Errorf("%q cannot be a separator", s)
	}

	return r, nil
}

// Errors returned by ParseCSV, to be checked with errors.Is.
var (
	// ErrEmptyCSV means the input has no header line: it is empty,
	// or only has a byte order mark or blank lines.
	ErrEmptyCSV = errors.New("CSV is empty")
	// ErrUTF16 means the input starts with a UTF-16 byte order mark.
	ErrUTF16 = errors.New("UTF-16 is not supported, save the file as UTF-8")
)

// ParseCSV reads a CSV with a header line from r, splitting fields
// with opts.Separator or, if it is 0, with the one detected by
// detectSeparator. A UTF-8 byte order mark at the start of r is skipped.
// Every row must have the same number of fields as the header.
// It also returns what it found: the separator used and whether there was a BOM.
func ParseCSV(r io.Reader, opts CSVOptions) (*Table, CSVInfo, error) {
	br := bufio.NewReader(r)
	bom, err := skipBOM(br)
	if err != nil {
		return nil, CSVInfo{}, fmt.Errorf("reading CSV: %w", err)
	}

	sep := opts.Separator
	if sep == 0 {
		header, err := peekHeader(br)
		if err != nil {
			return nil, CSVInfo{}, fmt.Errorf("detecting separator: %w", err)
		}
		sep = detectSeparator(header)
	}

	reader := csv.NewReader(br)
	reader.Comma = sep

	headers, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return nil, CSVInfo{}, ErrEmptyCSV
	}
	if err != nil {
		return nil, CSVInfo{}, fmt.Errorf("reading header: %w", err)
	}

	for i := range headers {
		headers[i] = strings.TrimSpace(headers[i])
	}

	table := &Table{Columns: headers}

	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if errors.Is(err, csv.ErrFieldCount) {
			return nil, CSVInfo{}, fmt.Errorf("reading rows: %w: got %d, want %d", err, len(row), len(headers))
		}
		if err != nil {
			return nil, CSVInfo{}, fmt.Errorf("reading rows: %w", err)
		}
		table.Rows = append(table.Rows, row)
	}

	return table, CSVInfo{Separator: sep, BOM: bom}, nil
}

// utf8BOM is the UTF-8 byte order mark that Excel and other Windows
// tools write at the start of a file.
const utf8BOM = "\xef\xbb\xbf"

// skipBOM consumes a UTF-8 byte order mark at the start of r and reports
// whether there was one; otherwise r is left untouched. Input shorter than
// the mark is not an error: it is left for the CSV parser to read.
// A UTF-16 byte order mark returns ErrUTF16.
func skipBOM(r *bufio.Reader) (bool, error) {
	b, err := r.Peek(len(utf8BOM))
	if err != nil && !errors.Is(err, io.EOF) {
		return false, err
	}

	if strings.HasPrefix(string(b), "\xff\xfe") || strings.HasPrefix(string(b), "\xfe\xff") {
		return false, ErrUTF16
	}

	if string(b) == utf8BOM {
		_, err = r.Discard(len(utf8BOM))
		if err != nil {
			return false, err
		}

		return true, nil
	}

	return false, nil
}

// separators are the field separators detectSeparator looks for,
// in order of preference when two appear the same number of times.
var separators = []rune{',', ';', '\t', '|'}

// peekHeader returns the first line of r, without its line break,
// and leaves r untouched. Only the bytes that fit in r's buffer are
// looked at, so a very long line is cut.
func peekHeader(r *bufio.Reader) ([]byte, error) {
	buf, err := r.Peek(r.Size())
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}

	header, _, _ := bytes.Cut(buf, []byte("\n"))

	return header, nil
}

// detectSeparator returns the separator that appears most often in
// header. Ties go to the earliest in separators, and a header without
// any of them (a single column) gets a comma.
func detectSeparator(header []byte) rune {
	best, bestCount := ',', 0

	for _, sep := range separators {
		n := bytes.Count(header, []byte(string(sep)))

		if n > bestCount {
			best, bestCount = sep, n
		}
	}

	return best
}

// LoadCSV opens the file at path and parses it with ParseCSV and opts,
// returning what ParseCSV returns.
func LoadCSV(path string, opts CSVOptions) (*Table, CSVInfo, error) {
	file, err := os.Open(path) //nolint:gosec // G304: path comes from the -csv flag, set by the user running the CLI
	if err != nil {
		return nil, CSVInfo{}, err // os.Open already includes the path in the message
	}
	defer file.Close()

	return ParseCSV(file, opts)
}

// WriteCSV writes the table to w as CSV, header line first.
func (t *Table) WriteCSV(w io.Writer) error {
	writer := csv.NewWriter(w)

	if err := writer.Write(t.Columns); err != nil {
		return fmt.Errorf("writing header: %w", err)
	}

	if err := writer.WriteAll(t.Rows); err != nil {
		return fmt.Errorf("writing rows: %w", err)
	}

	return nil
}

// ColumnIndex returns the index of the named column, or -1 if it doesn't exist.
func (t *Table) ColumnIndex(name string) int {
	return slices.Index(t.Columns, name)
}

// DropRows removes the rows whose value in column equals value
// and returns how many rows were removed.
func (t *Table) DropRows(column, value string) (int, error) {
	idx := t.ColumnIndex(column)
	if idx == -1 {
		return 0, fmt.Errorf("column %q not found", column)
	}

	before := len(t.Rows)
	t.Rows = slices.DeleteFunc(t.Rows, func(row []string) bool {
		return row[idx] == value
	})

	return before - len(t.Rows), nil
}

// DropColumn removes the named column from Columns and from every row.
// It returns an error, leaving the table unchanged, if the column doesn't exist.
func (t *Table) DropColumn(column string) error {
	idx := t.ColumnIndex(column)
	if idx == -1 {
		return fmt.Errorf("column %q not found", column)
	}

	t.Columns = slices.Delete(t.Columns, idx, idx+1)

	for i, row := range t.Rows {
		t.Rows[i] = slices.Delete(row, idx, idx+1)
	}

	return nil
}

// Filter holds the criteria used to select rows. A row is kept only if
// it matches every criterion; empty values and unknown columns are ignored.
type Filter struct {
	Query    string            // case-insensitive substring of any cell
	Contains map[string]string // column name -> case-insensitive substring
	Equals   map[string]string // column name -> exact value
}

// Filter returns a new table with the rows that match f.
// The receiver is never modified.
func (t *Table) Filter(f Filter) *Table {
	var conds []condition

	for col, v := range f.Contains {
		idx := t.ColumnIndex(col)
		if idx == -1 || v == "" {
			continue
		}

		conds = append(conds, condition{idx: idx, value: strings.ToLower(v), exact: false})
	}

	for col, v := range f.Equals {
		idx := t.ColumnIndex(col)
		if idx == -1 || v == "" {
			continue
		}

		conds = append(conds, condition{idx: idx, value: v, exact: true})
	}

	query := strings.ToLower(f.Query)

	rows := make([][]string, 0, len(t.Rows))

	for _, row := range t.Rows {
		if matchRow(row, query, conds) {
			rows = append(rows, row)
		}
	}

	return &Table{Columns: t.Columns, Rows: rows}
}

// condition is a Filter criterion resolved against a table's columns.
type condition struct {
	idx   int    // column index in each row
	value string // lowercased when exact is false
	exact bool   // true: cell == value; false: lowercased cell contains value
}

// matchRow reports whether row meets every condition and, if query
// is not empty, has a cell that contains it.
func matchRow(row []string, query string, conds []condition) bool {
	for _, c := range conds {
		cell := row[c.idx]
		if c.exact {
			if cell != c.value {
				return false
			}
		} else if !strings.Contains(strings.ToLower(cell), c.value) {
			return false
		}
	}

	if query == "" {
		return true
	}

	return slices.ContainsFunc(row, func(cell string) bool {
		return strings.Contains(strings.ToLower(cell), query)
	})
}

// Group returns a new table where the rows that are equal in every
// column except column are merged into one row. That row's cell in
// column lists the distinct values, sorted and joined with groupSeparator.
// Groups keep the order of their first row. An empty or unknown column
// returns an unsorted copy, like Sort. The receiver is never modified.
func (t *Table) Group(column string) *Table {
	idx := t.ColumnIndex(column)
	if idx == -1 {
		return &Table{Columns: t.Columns, Rows: slices.Clone(t.Rows)}
	}

	index := make(map[string]int) // group key -> position in rows and values
	var rows [][]string           // one row per group, in order of first appearance
	var values [][]string         // values[i] holds the column values of rows[i]

	for _, row := range t.Rows {
		// The key is every cell but the grouped one. Delete works on a
		// clone because it would shift the cells of the shared row.
		key := strings.Join(slices.Delete(slices.Clone(row), idx, idx+1), "\x00")

		i, ok := index[key]
		if !ok {
			i = len(rows)
			index[key] = i
			rows = append(rows, slices.Clone(row)) // cloned: its cell is overwritten below
			values = append(values, nil)
		}

		values[i] = append(values[i], row[idx])
	}

	for i, v := range values {
		slices.Sort(v)
		rows[i][idx] = strings.Join(slices.Compact(v), groupSeparator)
	}

	return &Table{Columns: t.Columns, Rows: rows}
}

// Sort holds a sort order. The zero value keeps the CSV order.
type Sort struct {
	Column string // column name; empty or unknown keeps the CSV order
	Desc   bool   // descending instead of ascending
}

// Sort returns a new table with the rows sorted by s.
// The receiver is never modified.
func (t *Table) Sort(s Sort) *Table {
	ordered := slices.Clone(t.Rows)

	idx := t.ColumnIndex(s.Column)
	if idx == -1 {
		return &Table{Columns: t.Columns, Rows: ordered}
	}

	slices.SortStableFunc(ordered, func(a, b []string) int {
		c := cmp.Compare(a[idx], b[idx])
		if s.Desc {
			return -c
		}
		return c
	})

	return &Table{
		Columns: t.Columns,
		Rows:    ordered,
	}
}

// Values returns the distinct non-empty values of column, sorted.
// It returns nil if the column doesn't exist.
func (t *Table) Values(column string) []string {
	idx := t.ColumnIndex(column)
	if idx == -1 {
		return nil
	}

	var values []string

	for _, row := range t.Rows {
		if row[idx] != "" {
			values = append(values, row[idx])
		}
	}

	slices.Sort(values)

	return slices.Compact(values)
}
