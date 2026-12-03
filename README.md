# tablescope

A small Go tool to browse, filter and sort CSV files in your browser.

## Scope

tablescope aims to be a **general-purpose CSV viewer**: load any CSV file,
detect its columns and offer search, filters, sorting and grouping on them,
with an optional configuration file to fine-tune what is detected.

It started as a fork of [fromscope](https://github.com/angelabad/fromscope),
a viewer built for one particular CSV format (repository/branch listings of
Dockerfile `FROM` lines). The goal is that fromscope's behaviour can be
reproduced with tablescope and a configuration file.

## Status

Early development. **For now tablescope behaves exactly like fromscope**: it
still expects fromscope's CSV format (see [Expected CSV format](#expected-csv-format)),
and the generic features are being added step by step. What works today:

- Loading a CSV file with a header row into memory.
- Dropping rows whose `tiene_from` column is `no`, then hiding that column.
- Serving the resulting table as a web page on `-addr` (default `:8080`).
- Filtering the table from the page, without reloading it (see [Filtering](#filtering)).
- Sorting the table by any column (see [Sorting](#sorting)).
- Grouping the rows that differ only in their branch (see [Grouping](#grouping)).
- Exporting the rows on screen to CSV (see [Exporting](#exporting)).

Planned:

- Removing everything specific to fromscope's CSV format.
- Reading CSV files from any source: UTF-8 BOM, and `,`, `;`, tab or `|`
  as separator, detected automatically.
- Detecting each column's type (text, number, date) and whether it gets a
  text filter or a dropdown.
- Sorting by type, so `9` comes before `10` and dates are in chronological order.
- Pagination, for large files.
- A configuration file to override what is detected: title, separator,
  column types, filters and labels, hidden columns, excluded rows and grouping.

## Expected CSV format

- First line is a header with the column names (surrounding spaces are trimmed).
- Every row must have the same number of fields as the header.
- A `tiene_from` column must exist; rows where it equals `no` are discarded,
  and the column itself is not shown in the web view.

Example:

```csv
repo,branch,tiene_from
app,master,si
app,develop,no
```

## Usage

Requires Go 1.27 or later.

```sh
go install github.com/angelabad/tablescope@latest
tablescope -csv path/to/file.csv
```

Or from a clone of the repository:

```sh
go build
./tablescope -csv path/to/file.csv
```

Then open <http://localhost:8080> in your browser.

### Flags

| Flag    | Default | Description                         |
|---------|---------|-------------------------------------|
| `-csv`  | —       | CSV file to load (required)         |
| `-addr` | `:8080` | TCP address to listen on            |

### Docker

```sh
docker build -t tablescope .
docker run --rm -p 8080:8080 -v "$PWD/file.csv:/data/data.csv:ro" tablescope
```

The image runs as an unprivileged user and reads the CSV from
`/data/data.csv`, so mount your file there (it must be readable by UID
65532). Flags given after the image name replace the default ones, for
example to read the file from another path:

```sh
docker run --rm -p 8080:8080 -v "$PWD:/data:ro" tablescope -csv /data/other.csv
```

### Filtering

The page has a global search box and a filter under each column header.
Results update as you type, and the row counter shows how many rows match
out of the total. A row is shown only if it matches every filter:

- **Search box**: case-insensitive substring of any cell in the row.
- **Column filters**: case-insensitive substring of that column.
- **`rama` column**: a dropdown with its distinct values, matched exactly.

The filtered rows are served by `GET /rows` as an HTML fragment, which the
page calls through htmx. It takes the same criteria as query parameters, so
it can also be used directly: `q` for the search, and `f.` followed by the
column name for each column filter (for example `f.rama`):

```sh
curl 'http://localhost:8080/rows?q=alpine&f.rama=master'
```

Empty parameters and unknown column names are ignored.

### Sorting

Rows are shown in CSV order until you click a column header, which sorts the
table by that column in ascending order. Clicking the same header again
toggles between ascending and descending; an arrow marks the active column
and its direction. The order is kept while you filter, and filters are kept
when you change the order.

Values are compared as plain text, byte by byte: uppercase sorts before
lowercase and `10` before `9`. Rows with equal values keep their CSV order.

`GET /rows` takes the order as query parameters: `sort` for the column and
`dir` (`asc` or `desc`) for the direction. For example:

```sh
curl 'http://localhost:8080/rows?f.rama=master&sort=repositorio&dir=desc'
```

An unknown column keeps the CSV order.

### Grouping

The **Group branches** switch merges the rows that are equal in every column
except `rama` into a single row, whose `rama` cell lists their branches,
sorted and without duplicates (for example `develop, main, master`). Rows that
differ in any other column, such as `stage`, stay apart. The row counter then
shows how many groups there are and how many rows they come from.

Grouping is applied after the filters and before sorting: filters match the
original rows, and sorting by `rama` compares the merged lists as text.

`GET /rows` groups the rows when the `group` parameter is not empty:

```sh
curl 'http://localhost:8080/rows?group=on&q=alpine&sort=repositorio'
```

### Exporting

The **Export CSV** button downloads the rows exactly as the page shows them:
filtered, grouped if the switch is on, and in the current order. The file is
named `tablescope.csv`, has the same columns as the table and starts with a
header line. Cell values are written as they are in the source CSV, and grouped
`rama` cells keep their branch list (for example `"develop, main"`).

The download is served by `GET /export`, which takes the same query parameters
as `GET /rows`:

```sh
curl -o tablescope.csv 'http://localhost:8080/export?group=on&q=alpine&sort=repositorio&dir=desc'
```

Without parameters it exports every row in CSV order.

## Development

Linting requires [golangci-lint](https://golangci-lint.run/docs/welcome/install/)
in your `PATH`.

```sh
make help    # list the available targets
make fmt     # format the code (fixes most lint issues)
make check   # run every quality check, the same as CI
make build   # build the tablescope binary
make css     # rebuild static/app.css after changing classes in templates/
```

The stylesheet is built with the [Tailwind CSS](https://tailwindcss.com/docs/installation/tailwind-cli)
v4 standalone CLI (override the binary with `make css TAILWIND=/path/to/tailwindcss`).
The generated `static/app.css` is committed, so building the Go binary does not
require Tailwind. CI runs `make css-check` to make sure it matches the templates;
use the same Tailwind version as CI (pinned in `.github/workflows/ci.yml`), since
the output is compared byte for byte.

[htmx](https://htmx.org/) 4.0.2 is vendored in `static/htmx.min.js` (the
minified file does not include its version). To update it, replace the file
with the `dist/htmx.min.js` of the new release and change the version here.

## License

[MIT](LICENSE)
