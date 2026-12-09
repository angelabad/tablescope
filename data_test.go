package main

import (
	"encoding/csv"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestParseCSV(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantColumns []string
		wantRows    int
		wantErr     error // nil = no error expected; checked with errors.Is
	}{
		{
			name:        "valid CSV",
			input:       "repo,branch\napp,master\napp,develop\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    2,
		},
		{
			name:        "header only",
			input:       "repo,branch\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    0,
		},
		{
			name:        "trims spaces in header",
			input:       " repo , branch \napp,master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    1,
		},
		{
			name:        "windows line endings",
			input:       "repo,branch\r\napp,master\r\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    1,
		},
		{
			name:    "empty input",
			input:   "",
			wantErr: ErrEmptyCSV,
		},
		{
			name:    "only blank lines",
			input:   "\n\r\n\n",
			wantErr: ErrEmptyCSV,
		},
		{
			name:    "row with extra field",
			input:   "repo,branch\napp,master,extra\n",
			wantErr: csv.ErrFieldCount,
		},
		{
			name:    "row with missing field",
			input:   "repo,branch\napp\n",
			wantErr: csv.ErrFieldCount,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{})

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected error %v, got %v", tt.wantErr, err)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(table.Columns, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", table.Columns, tt.wantColumns)
			}
			if len(table.Rows) != tt.wantRows {
				t.Errorf("rows = %d, want %d", len(table.Rows), tt.wantRows)
			}
		})
	}
}

// TestParseCSVSeparator checks that a separator set in the options is
// used as is, whatever the content looks like.
func TestParseCSVSeparator(t *testing.T) {
	tests := []struct {
		name        string
		separator   rune
		input       string
		wantColumns []string
		wantRows    int
		wantErr     bool
	}{
		{
			name:        "semicolon",
			separator:   ';',
			input:       "repo;branch\napp;master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    1,
		},
		{
			name:        "tab",
			separator:   '\t',
			input:       "repo\tbranch\napp\tmaster\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    1,
		},
		{
			name:        "pipe",
			separator:   '|',
			input:       "repo|branch\napp|master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    1,
		},
		{
			name:        "forced comma wins over the content",
			separator:   ',',
			input:       "repo;branch\napp;master\n",
			wantColumns: []string{"repo;branch"},
			wantRows:    1,
		},
		{
			name:      "quote is not a valid separator",
			separator: '"',
			input:     "repo\"branch\n",
			wantErr:   true,
		},
		{
			name:      "newline is not a valid separator",
			separator: '\n',
			input:     "repo\nbranch\n",
			wantErr:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{Separator: tt.separator})

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected an error, got nil")
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(table.Columns, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", table.Columns, tt.wantColumns)
			}
			if len(table.Rows) != tt.wantRows {
				t.Errorf("rows = %d, want %d", len(table.Rows), tt.wantRows)
			}
		})
	}
}

// TestParseCSVBOM checks that a UTF-8 byte order mark at the start of
// the file is dropped, so it doesn't end up in the first column name.
func TestParseCSVBOM(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantColumns []string
		wantRows    [][]string
	}{
		{
			name:        "BOM before the header",
			input:       "\xef\xbb\xbfrepo,branch\napp,master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "BOM before a header with only spaces trimmed",
			input:       "\xef\xbb\xbf repo , branch \napp,master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "BOM is only dropped at the start",
			input:       "repo,branch\n\xef\xbb\xbfapp,master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"\xef\xbb\xbfapp", "master"}},
		},
		{
			name:        "input shorter than a BOM",
			input:       "a\n",
			wantColumns: []string{"a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(table.Columns, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", table.Columns, tt.wantColumns)
			}
			if !slices.EqualFunc(table.Rows, tt.wantRows, slices.Equal) {
				t.Errorf("rows = %q, want %q", table.Rows, tt.wantRows)
			}
		})
	}
}

func TestParseCSVOnlyBOM(t *testing.T) {
	_, _, err := ParseCSV(strings.NewReader("\xef\xbb\xbf"), CSVOptions{})
	if !errors.Is(err, ErrEmptyCSV) {
		t.Errorf("error = %v, want %v", err, ErrEmptyCSV)
	}
}

func TestParseCSVUTF16(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{name: "little endian", input: "\xff\xfer\x00e\x00p\x00o\x00"},
		{name: "big endian", input: "\xfe\xff\x00r\x00e\x00p\x00o"},
		{name: "only the mark", input: "\xff\xfe"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{})
			if !errors.Is(err, ErrUTF16) {
				t.Errorf("error = %v, want %v", err, ErrUTF16)
			}
		})
	}
}

// TestParseCSVReadError checks that an error from the reader is returned,
// including one that happens while looking for the BOM.
func TestParseCSVReadError(t *testing.T) {
	errRead := errors.New("read failed")

	_, _, err := ParseCSV(iotest.ErrReader(errRead), CSVOptions{})
	if !errors.Is(err, errRead) {
		t.Errorf("error = %v, want %v", err, errRead)
	}
}

func TestParseSeparator(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    rune
		wantErr bool
	}{
		{name: "empty means not set", input: "", want: 0},
		{name: "comma", input: ",", want: ','},
		{name: "semicolon", input: ";", want: ';'},
		{name: "pipe", input: "|", want: '|'},
		{name: "tab character", input: "\t", want: '\t'},
		{name: "tab by name", input: "tab", want: '\t'},
		{name: "non-ASCII character", input: "¦", want: '¦'},
		{name: "more than one character", input: ";;", wantErr: true},
		{name: "quote", input: `"`, wantErr: true},
		{name: "newline", input: "\n", wantErr: true},
		{name: "carriage return", input: "\r", wantErr: true},
		{name: "invalid UTF-8", input: "\xff", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSeparator(tt.input)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got %q", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("separator = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDetectSeparator(t *testing.T) {
	tests := []struct {
		name   string
		header string
		want   rune
	}{
		{name: "comma", header: "repo,branch,image", want: ','},
		{name: "semicolon", header: "repo;branch;image", want: ';'},
		{name: "tab", header: "repo\tbranch\timage", want: '\t'},
		{name: "pipe", header: "repo|branch|image", want: '|'},
		{name: "most frequent wins", header: "repo;branch;size, MB", want: ';'},
		{name: "tie keeps the order of the list", header: "repo,branch;image", want: ','},
		{name: "no separator means comma", header: "repo", want: ','},
		{name: "empty header means comma", header: "", want: ','},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectSeparator([]byte(tt.header)); got != tt.want {
				t.Errorf("separator = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestParseCSVDetectsSeparator checks that ParseCSV detects the separator
// from the header line when the options don't set one.
func TestParseCSVDetectsSeparator(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		wantColumns []string
		wantRows    [][]string
	}{
		{
			name:        "comma",
			input:       "repo,branch\napp,master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "semicolon with decimal commas",
			input:       "repo;size\napp;1,5\n",
			wantColumns: []string{"repo", "size"},
			wantRows:    [][]string{{"app", "1,5"}},
		},
		{
			name:        "tab",
			input:       "repo\tbranch\napp\tmaster\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "pipe",
			input:       "repo|branch\napp|master\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "only the header line counts",
			input:       "repo;branch\napp;a,b,c\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "a,b,c"}},
		},
		{
			name:        "BOM and semicolon",
			input:       "\xef\xbb\xbfrepo;branch\r\napp;master\r\n",
			wantColumns: []string{"repo", "branch"},
			wantRows:    [][]string{{"app", "master"}},
		},
		{
			name:        "single column",
			input:       "repo\napp\nweb\n",
			wantColumns: []string{"repo"},
			wantRows:    [][]string{{"app"}, {"web"}},
		},
		{
			name:        "header only",
			input:       "repo;branch\n",
			wantColumns: []string{"repo", "branch"},
		},
		{
			name:        "header without a final newline",
			input:       "repo|branch",
			wantColumns: []string{"repo", "branch"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{})
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(table.Columns, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", table.Columns, tt.wantColumns)
			}
			if !slices.EqualFunc(table.Rows, tt.wantRows, slices.Equal) {
				t.Errorf("rows = %q, want %q", table.Rows, tt.wantRows)
			}
		})
	}
}

// TestParseCSVDetectsWrongSeparator documents the known limit of looking
// only at the header: a quoted name with another separator inside can
// win. Parsing then fails instead of showing a wrong table.
func TestParseCSVDetectsWrongSeparator(t *testing.T) {
	input := "\"name, surname\";age\nAda;36\n"

	if _, _, err := ParseCSV(strings.NewReader(input), CSVOptions{}); err == nil {
		t.Fatal("expected an error, got nil")
	}

	// Forcing the separator is the way out.
	table, _, err := ParseCSV(strings.NewReader(input), CSVOptions{Separator: ';'})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"name, surname", "age"}
	if !slices.Equal(table.Columns, want) {
		t.Errorf("columns = %q, want %q", table.Columns, want)
	}
}

// TestParseCSVReadErrorAfterBOM checks that a read error while looking
// at the header line is returned.
func TestParseCSVReadErrorAfterBOM(t *testing.T) {
	errRead := errors.New("read failed")
	r := io.MultiReader(strings.NewReader("repo"), iotest.ErrReader(errRead))

	_, _, err := ParseCSV(r, CSVOptions{})
	if !errors.Is(err, errRead) {
		t.Errorf("error = %v, want %v", err, errRead)
	}
}

// TestParseCSVInfo checks what ParseCSV reports about the file it read.
func TestParseCSVInfo(t *testing.T) {
	tests := []struct {
		name  string
		input string
		opts  CSVOptions
		want  CSVInfo
	}{
		{
			name:  "detected comma, no BOM",
			input: "repo,branch\napp,master\n",
			want:  CSVInfo{Separator: ','},
		},
		{
			name:  "detected semicolon with BOM",
			input: "\xef\xbb\xbfrepo;branch\napp;master\n",
			want:  CSVInfo{Separator: ';', BOM: true},
		},
		{
			name:  "single column",
			input: "repo\napp\n",
			want:  CSVInfo{Separator: ','},
		},
		{
			name:  "forced separator is reported as is",
			input: "\xef\xbb\xbfrepo,branch\napp,master\n",
			opts:  CSVOptions{Separator: '|'},
			want:  CSVInfo{Separator: '|', BOM: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, info, err := ParseCSV(strings.NewReader(tt.input), tt.opts)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if info != tt.want {
				t.Errorf("info = %+v, want %+v", info, tt.want)
			}
		})
	}
}

// TestParseCSVFieldCountError checks that a row with the wrong number of
// fields gives its line number and how many fields it has and should have.
func TestParseCSVFieldCountError(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantLine int
		wantText string
	}{
		{
			name:     "missing field",
			input:    "repo,branch\napp,master\nweb\n",
			wantLine: 3,
			wantText: "got 1, want 2",
		},
		{
			name:     "extra field",
			input:    "repo,branch\napp,master,extra\n",
			wantLine: 2,
			wantText: "got 3, want 2",
		},
		{
			name:     "BOM and detected semicolon keep the line numbers",
			input:    "\xef\xbb\xbfrepo;branch\napp;master\nweb;dev;x\n",
			wantLine: 3,
			wantText: "got 3, want 2",
		},
		{
			name:     "multi-line quoted field counts its lines",
			input:    "repo,notes\napp,\"one\ntwo\"\nweb\n",
			wantLine: 4,
			wantText: "got 1, want 2",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := ParseCSV(strings.NewReader(tt.input), CSVOptions{})
			if !errors.Is(err, csv.ErrFieldCount) {
				t.Fatalf("error = %v, want %v", err, csv.ErrFieldCount)
			}

			var perr *csv.ParseError
			if !errors.As(err, &perr) {
				t.Fatalf("error %v is not a *csv.ParseError", err)
			}
			if perr.Line != tt.wantLine {
				t.Errorf("line = %d, want %d", perr.Line, tt.wantLine)
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("error %q does not contain %q", err, tt.wantText)
			}
		})
	}
}

func TestLoadCSV(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte("repo,branch\napp,master\nweb,develop\n"), 0o600); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}

	table, info, err := LoadCSV(path, CSVOptions{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantColumns := []string{"repo", "branch"}
	if !slices.Equal(table.Columns, wantColumns) {
		t.Errorf("columns = %q, want %q", table.Columns, wantColumns)
	}
	if len(table.Rows) != 2 {
		t.Errorf("rows = %d, want 2", len(table.Rows))
	}
	if want := (CSVInfo{Separator: ','}); info != want {
		t.Errorf("info = %+v, want %+v", info, want)
	}
}

func TestLoadCSVMissingFile(t *testing.T) {
	_, _, err := LoadCSV(filepath.Join(t.TempDir(), "missing.csv"), CSVOptions{})
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error = %v, want %v", err, fs.ErrNotExist)
	}
}

func TestWriteCSV(t *testing.T) {
	tests := []struct {
		name  string
		table *Table
		want  string
	}{
		{
			name: "plain values",
			table: &Table{
				Columns: []string{"repo", "branch"},
				Rows:    [][]string{{"app", "master"}, {"web", "develop"}},
			},
			want: "repo,branch\napp,master\nweb,develop\n",
		},
		{
			name:  "header only",
			table: &Table{Columns: []string{"repo", "branch"}},
			want:  "repo,branch\n",
		},
		{
			name: "quotes commas, quotes and newlines",
			table: &Table{
				Columns: []string{"repo", "branch"},
				Rows:    [][]string{{`say "hi"`, "develop, main\nmaster"}},
			},
			want: "repo,branch\n\"say \"\"hi\"\"\",\"develop, main\nmaster\"\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf strings.Builder

			if err := tt.table.WriteCSV(&buf); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := buf.String(); got != tt.want {
				t.Errorf("output = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestWriteCSVRoundTrip checks that ParseCSV reads back what WriteCSV writes.
func TestWriteCSVRoundTrip(t *testing.T) {
	want := &Table{
		Columns: []string{"repo", "rama", "image"},
		Rows: [][]string{
			{"app", "develop, main", "alpine:3.20"},
			{"web", `quoted "tag"`, "line\nbreak"},
			{"api", "", ""},
		},
	}

	var buf strings.Builder
	if err := want.WriteCSV(&buf); err != nil {
		t.Fatalf("writing: %v", err)
	}

	got, _, err := ParseCSV(strings.NewReader(buf.String()), CSVOptions{})
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}

	if !slices.Equal(got.Columns, want.Columns) {
		t.Errorf("columns = %q, want %q", got.Columns, want.Columns)
	}
	if !slices.EqualFunc(got.Rows, want.Rows, slices.Equal) {
		t.Errorf("rows = %q, want %q", got.Rows, want.Rows)
	}
}

// errWriter is an io.Writer that always fails.
type errWriter struct{}

var errWrite = errors.New("write failed")

func (errWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

func TestWriteCSVError(t *testing.T) {
	table := &Table{
		Columns: []string{"repo"},
		Rows:    [][]string{{"app"}},
	}

	err := table.WriteCSV(errWriter{})
	if !errors.Is(err, errWrite) {
		t.Errorf("error = %v, want %v", err, errWrite)
	}
}

func TestColumnIndex(t *testing.T) {
	table := &Table{Columns: []string{"repo", "branch", "image"}}

	if got := table.ColumnIndex("branch"); got != 1 {
		t.Errorf("ColumnIndex(branch) = %d, want 1", got)
	}
	if got := table.ColumnIndex("missing"); got != -1 {
		t.Errorf("ColumnIndex(missing) = %d, want -1", got)
	}
}

func TestDropRows(t *testing.T) {
	newTable := func() *Table {
		return &Table{
			Columns: []string{"repo", "has_from"},
			Rows: [][]string{
				{"a", "yes"},
				{"b", "no"},
				{"c", "yes"},
				{"d", "no"},
			},
		}
	}

	t.Run("removes matching rows", func(t *testing.T) {
		table := newTable()

		dropped, err := table.DropRows("has_from", "no")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dropped != 2 {
			t.Errorf("dropped = %d, want 2", dropped)
		}

		want := [][]string{{"a", "yes"}, {"c", "yes"}}
		if !slices.EqualFunc(table.Rows, want, slices.Equal) {
			t.Errorf("rows = %q, want %q", table.Rows, want)
		}
	})

	t.Run("no matches", func(t *testing.T) {
		table := newTable()

		dropped, err := table.DropRows("has_from", "maybe")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if dropped != 0 || len(table.Rows) != 4 {
			t.Errorf("dropped = %d, rows = %d; want 0 and 4", dropped, len(table.Rows))
		}
	})

	t.Run("unknown column", func(t *testing.T) {
		table := newTable()

		if _, err := table.DropRows("missing", "no"); err == nil {
			t.Fatal("expected an error, got nil")
		}
		if len(table.Rows) != 4 {
			t.Errorf("rows = %d, want 4 (table must not change)", len(table.Rows))
		}
	})
}

func TestDropColumn(t *testing.T) {
	newTable := func() *Table {
		return &Table{
			Columns: []string{"repo", "has_from", "image"},
			Rows: [][]string{
				{"a", "yes", "alpine"},
				{"b", "no", "debian"},
			},
		}
	}

	tests := []struct {
		name        string
		column      string
		wantColumns []string
		wantRows    [][]string
	}{
		{
			name:        "middle column",
			column:      "has_from",
			wantColumns: []string{"repo", "image"},
			wantRows:    [][]string{{"a", "alpine"}, {"b", "debian"}},
		},
		{
			name:        "first column",
			column:      "repo",
			wantColumns: []string{"has_from", "image"},
			wantRows:    [][]string{{"yes", "alpine"}, {"no", "debian"}},
		},
		{
			name:        "last column",
			column:      "image",
			wantColumns: []string{"repo", "has_from"},
			wantRows:    [][]string{{"a", "yes"}, {"b", "no"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newTable()

			if err := table.DropColumn(tt.column); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !slices.Equal(table.Columns, tt.wantColumns) {
				t.Errorf("columns = %q, want %q", table.Columns, tt.wantColumns)
			}
			if !slices.EqualFunc(table.Rows, tt.wantRows, slices.Equal) {
				t.Errorf("rows = %q, want %q", table.Rows, tt.wantRows)
			}
		})
	}

	t.Run("unknown column", func(t *testing.T) {
		table := newTable()

		if err := table.DropColumn("missing"); err == nil {
			t.Fatal("expected an error, got nil")
		}
		if len(table.Columns) != 3 || len(table.Rows[0]) != 3 {
			t.Errorf("table changed: columns = %q, rows = %q", table.Columns, table.Rows)
		}
	})
}

// newFilterTable returns a table for the Filter and Values tests.
// "develop" and "development" check that Equals is an exact match.
func newFilterTable() *Table {
	return &Table{
		Columns: []string{"repo", "rama", "imagen"},
		Rows: [][]string{
			{"aem-atc", "master", "cypress/included:13.14.1"},
			{"web", "develop", "node:20-alpine"},
			{"api", "development", "Alpine:3.20"},
			{"api", "master", ""},
		},
	}
}

func TestFilter(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		want   []string // "repo/rama" of the expected rows, in order
	}{
		{
			name:   "empty filter keeps every row",
			filter: Filter{},
			want:   []string{"aem-atc/master", "web/develop", "api/development", "api/master"},
		},
		{
			name:   "query is case-insensitive",
			filter: Filter{Query: "ALPINE"},
			want:   []string{"web/develop", "api/development"},
		},
		{
			name:   "query matches any column",
			filter: Filter{Query: "master"},
			want:   []string{"aem-atc/master", "api/master"},
		},
		{
			name:   "contains is case-insensitive",
			filter: Filter{Contains: map[string]string{"imagen": "alpine"}},
			want:   []string{"web/develop", "api/development"},
		},
		{
			name:   "contains only looks at its column",
			filter: Filter{Contains: map[string]string{"repo": "master"}},
			want:   []string{},
		},
		{
			name:   "equals is an exact match",
			filter: Filter{Equals: map[string]string{"rama": "develop"}},
			want:   []string{"web/develop"},
		},
		{
			name:   "equals is case-sensitive",
			filter: Filter{Equals: map[string]string{"rama": "Master"}},
			want:   []string{},
		},
		{
			name: "every criterion must match",
			filter: Filter{
				Query:    "alpine",
				Contains: map[string]string{"repo": "api"},
				Equals:   map[string]string{"rama": "development"},
			},
			want: []string{"api/development"},
		},
		{
			name: "empty values are ignored",
			filter: Filter{
				Contains: map[string]string{"repo": ""},
				Equals:   map[string]string{"rama": ""},
			},
			want: []string{"aem-atc/master", "web/develop", "api/development", "api/master"},
		},
		{
			name: "unknown columns are ignored",
			filter: Filter{
				Contains: map[string]string{"nope": "x"},
				Equals:   map[string]string{"nope": "x"},
			},
			want: []string{"aem-atc/master", "web/develop", "api/development", "api/master"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newFilterTable()

			got := table.Filter(tt.filter)

			if !slices.Equal(got.Columns, table.Columns) {
				t.Errorf("Columns = %q, want %q", got.Columns, table.Columns)
			}
			keys := []string{}
			for _, row := range got.Rows {
				keys = append(keys, row[0]+"/"+row[1])
			}
			if !slices.Equal(keys, tt.want) {
				t.Errorf("rows = %q, want %q", keys, tt.want)
			}
		})
	}
}

func TestFilterDoesNotModifyTable(t *testing.T) {
	table := newFilterTable()
	want := newFilterTable()

	got := table.Filter(Filter{Equals: map[string]string{"rama": "master"}})

	if len(got.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(got.Rows))
	}
	if !slices.EqualFunc(table.Rows, want.Rows, slices.Equal) {
		t.Errorf("Filter modified the table rows: %q", table.Rows)
	}
	if !slices.Equal(table.Columns, want.Columns) {
		t.Errorf("Filter modified the table columns: %q", table.Columns)
	}
}

func TestValues(t *testing.T) {
	tests := []struct {
		column string
		want   []string
	}{
		{"rama", []string{"develop", "development", "master"}},                            // sorted and distinct
		{"imagen", []string{"Alpine:3.20", "cypress/included:13.14.1", "node:20-alpine"}}, // no empty value
		{"nope", nil},
	}

	for _, tt := range tests {
		t.Run(tt.column, func(t *testing.T) {
			got := newFilterTable().Values(tt.column)
			if !slices.Equal(got, tt.want) || (tt.want == nil) != (got == nil) {
				t.Errorf("Values(%q) = %#v, want %#v", tt.column, got, tt.want)
			}
		})
	}
}

// newGroupTable returns a table where rows 0 and 2 differ only in rama,
// row 3 differs from them in stage too, and row 4 duplicates row 1.
func newGroupTable() *Table {
	return &Table{
		Columns: []string{"repo", "rama", "imagen", "stage"},
		Rows: [][]string{
			{"app", "master", "alpine:3.20", ""},
			{"web", "develop", "nginx:1.27", ""},
			{"app", "develop", "alpine:3.20", ""},
			{"app", "main", "alpine:3.20", "builder"},
			{"web", "develop", "nginx:1.27", ""},
		},
	}
}

func TestGroup(t *testing.T) {
	tests := []struct {
		name   string
		column string
		want   [][]string
	}{
		{
			name:   "merges rows that differ only in the column",
			column: "rama",
			want: [][]string{
				{"app", "develop, master", "alpine:3.20", ""}, // values sorted
				{"web", "develop", "nginx:1.27", ""},          // duplicates removed
				{"app", "main", "alpine:3.20", "builder"},     // other stage, own group
			},
		},
		{
			name:   "works with any column",
			column: "stage",
			want: [][]string{
				{"app", "master", "alpine:3.20", ""},
				{"web", "develop", "nginx:1.27", ""},
				{"app", "develop", "alpine:3.20", ""},
				{"app", "main", "alpine:3.20", "builder"},
			},
		},
		{
			name:   "empty column keeps every row",
			column: "",
			want:   newGroupTable().Rows,
		},
		{
			name:   "unknown column keeps every row",
			column: "nope",
			want:   newGroupTable().Rows,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newGroupTable()

			got := table.Group(tt.column)

			if !slices.Equal(got.Columns, table.Columns) {
				t.Errorf("Columns = %q, want %q", got.Columns, table.Columns)
			}
			if !slices.EqualFunc(got.Rows, tt.want, slices.Equal) {
				t.Errorf("Rows = %q, want %q", got.Rows, tt.want)
			}
		})
	}
}

func TestGroupEmptyTable(t *testing.T) {
	table := &Table{Columns: []string{"repo", "rama"}}

	got := table.Group("rama")

	if len(got.Rows) != 0 {
		t.Errorf("Rows = %q, want none", got.Rows)
	}
}

func TestGroupDoesNotModifyTable(t *testing.T) {
	table := newGroupTable()
	want := newGroupTable()

	got := table.Group("rama")

	if got.Rows[0][1] != "develop, master" {
		t.Fatalf("got first rama %q, want %q", got.Rows[0][1], "develop, master")
	}
	if !slices.EqualFunc(table.Rows, want.Rows, slices.Equal) {
		t.Errorf("Group modified the table rows: %q", table.Rows)
	}
	if !slices.Equal(table.Columns, want.Columns) {
		t.Errorf("Group modified the table columns: %q", table.Columns)
	}
}

func TestGroupWithoutColumnReturnsCopy(t *testing.T) {
	for _, column := range []string{"", "nope"} {
		table := newGroupTable()

		got := table.Group(column)

		if got == table || &got.Rows[0] == &table.Rows[0] {
			t.Errorf("Group(%q) shares the receiver's rows, want a copy", column)
		}
	}
}

func TestSort(t *testing.T) {
	tests := []struct {
		name string
		sort Sort
		want []string // "repo/rama" of the expected rows, in order
	}{
		{
			name: "zero value keeps the CSV order",
			sort: Sort{},
			want: []string{"aem-atc/master", "web/develop", "api/development", "api/master"},
		},
		{
			name: "unknown column keeps the CSV order",
			sort: Sort{Column: "nope"},
			want: []string{"aem-atc/master", "web/develop", "api/development", "api/master"},
		},
		{
			name: "ascending, ties keep the CSV order",
			sort: Sort{Column: "repo"},
			want: []string{"aem-atc/master", "api/development", "api/master", "web/develop"},
		},
		{
			name: "descending, ties keep the CSV order",
			sort: Sort{Column: "repo", Desc: true},
			want: []string{"web/develop", "api/development", "api/master", "aem-atc/master"},
		},
		{
			name: "empty values first",
			sort: Sort{Column: "imagen"},
			want: []string{"api/master", "api/development", "aem-atc/master", "web/develop"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			table := newFilterTable()

			got := table.Sort(tt.sort)

			if !slices.Equal(got.Columns, table.Columns) {
				t.Errorf("Columns = %q, want %q", got.Columns, table.Columns)
			}
			keys := []string{}
			for _, row := range got.Rows {
				keys = append(keys, row[0]+"/"+row[1])
			}
			if !slices.Equal(keys, tt.want) {
				t.Errorf("rows = %q, want %q", keys, tt.want)
			}
		})
	}
}

func TestSortDoesNotModifyTable(t *testing.T) {
	table := newFilterTable()
	want := newFilterTable()

	got := table.Sort(Sort{Column: "repo", Desc: true})

	if got.Rows[0][0] != "web" {
		t.Fatalf("got first repo %q, want web", got.Rows[0][0])
	}
	if !slices.EqualFunc(table.Rows, want.Rows, slices.Equal) {
		t.Errorf("Sort modified the table rows: %q", table.Rows)
	}
	if !slices.Equal(table.Columns, want.Columns) {
		t.Errorf("Sort modified the table columns: %q", table.Columns)
	}
}

func TestSortWithoutColumnReturnsCopy(t *testing.T) {
	for _, s := range []Sort{{}, {Column: "nope"}} {
		table := newFilterTable()

		got := table.Sort(s)

		if got == table || &got.Rows[0] == &table.Rows[0] {
			t.Errorf("Sort(%+v) shares the receiver's rows, want a copy", s)
		}
	}
}
