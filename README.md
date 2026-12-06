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

Early development. tablescope loads any CSV file with a header row (see
[Expected CSV format](#expected-csv-format)) and shows every row and column
as they are. Nothing specific to fromscope's format is left: dropping rows,
hiding columns and grouping will come back through the configuration file.
What works today:

- Loading a CSV file with a header row into memory.
- Serving it as a web page on `-addr` (default `:8080`), with the file name
  and the row counter in the header.
- Filtering the table from the page, without reloading it (see [Filtering](#filtering)).
- Sorting the table by any column (see [Sorting](#sorting)).
- Exporting the rows on screen to CSV (see [Exporting](#exporting)).
- Structured logs and an access log, as text or JSON (see [Logging](#logging)).

Planned:

- Reading CSV files from any source: UTF-8 BOM, and `,`, `;`, tab or `|`
  as separator, detected automatically.
- Detecting each column's type (text, number, date) and whether it gets a
  text filter or a dropdown.
- Sorting by type, so `9` comes before `10` and dates are in chronological order.
- Pagination, for large files.
- A configuration file to override what is detected: title, description,
  separator, column types, filters and labels, hidden columns, excluded rows
  and grouping (merging the rows that differ only in one column).

## Expected CSV format

- First line is a header with the column names (surrounding spaces are trimmed).
- Every row must have the same number of fields as the header.
- Fields are separated by commas; other separators are planned.

Any column names work. Example:

```csv
name,city,score
Ada,London,36
Grace,New York,85
Linus,Helsinki,56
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

| Flag          | Default | Description                                         |
|---------------|---------|-----------------------------------------------------|
| `-csv`        | —       | CSV file to load (required)                         |
| `-addr`       | `:8080` | TCP address to listen on                            |
| `-log-level`  | `info`  | Minimum log level: `debug`, `info`, `warn`, `error` |
| `-log-format` | `text`  | Log format: `text` or `json`                        |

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

The page header shows the name of the file that was loaded, so with the
first command it always says `data.csv`. To see the real name, mount the
directory and pass `-csv`, as in the second command.

### Logging

tablescope logs to stderr, as `text` for reading in a terminal or as
`json`, one object per line, for a log aggregator. Besides the startup
messages, it logs one `request` line for every HTTP request when it
ends, with these fields:

| Field      | Description                                             |
|------------|---------------------------------------------------------|
| `method`   | HTTP method                                             |
| `path`     | Requested path, without the query string                |
| `status`   | Response status code                                    |
| `bytes`    | Bytes of the response body                              |
| `duration` | Time to serve the request (nanoseconds in JSON)         |
| `htmx`     | Whether the page sent it through htmx (`HX-Request`)    |
| `remote`   | Client address and port, as seen by the server          |
| `query`    | Query string, only at `debug` level (see below)         |

For example, the same request in each format:

```text
time=2026-12-06T18:57:20.913+01:00 level=INFO msg=request method=GET path=/rows status=200 bytes=586846 duration=5.95184ms htmx=true remote=127.0.0.1:59822
```

```json
{"time":"2026-12-06T18:57:20.913+01:00","level":"INFO","msg":"request","method":"GET","path":"/rows","status":200,"bytes":586846,"duration":5951840,"htmx":true,"remote":"127.0.0.1:59822"}
```

`-log-level` sets the minimum level that is logged. Each level includes
the ones above it:

| Level   | What is logged                                                            |
|---------|---------------------------------------------------------------------------|
| `error` | 5xx responses, template errors and errors reported by `net/http` (panics) |
| `warn`  | 4xx responses and responses that could not be written to the client       |
| `info`  | Startup, and requests to `/`, `/rows` and `/export`                       |
| `debug` | Static files under `/static/`, and the query string of each request       |

The query string holds the user's searches and column filters, which may
be internal data, so it is only logged at `debug` level. Keep that in
mind before enabling it where the logs are shared or kept.

The page asks for `/rows` each time you pause while typing in a filter,
so at `info` level searching produces a burst of lines. Use
`-log-level warn` to log only what went wrong.

With Docker the logs go to `docker logs`. Since flags given after the
image name replace the default ones, pass `-csv` as well when changing
the log settings:

```sh
docker run --rm -p 8080:8080 -v "$PWD/file.csv:/data/data.csv:ro" \
  tablescope -csv /data/data.csv -log-format json
```

### Filtering

The page has a global search box and a filter under each column header.
Results update as you type, and the row counter shows how many rows match
out of the total. A row is shown only if it matches every filter:

- **Search box**: case-insensitive substring of any cell in the row.
- **Column filters**: case-insensitive substring of that column.

The filtered rows are served by `GET /rows` as an HTML fragment, which the
page calls through htmx. It takes the same criteria as query parameters, so
it can also be used directly: `q` for the search, and `f.` followed by the
column name for each column filter (for example `f.city`):

```sh
curl 'http://localhost:8080/rows?q=ada&f.city=london'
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
curl 'http://localhost:8080/rows?q=a&sort=score&dir=desc'
```

An unknown column keeps the CSV order.

### Exporting

The **Export CSV** button downloads the rows exactly as the page shows them:
filtered and in the current order. The file is named `tablescope.csv`, has
the same columns as the table and starts with a header line. Cell values are
written as they are in the source CSV.

The download is served by `GET /export`, which takes the same query parameters
as `GET /rows`:

```sh
curl -o tablescope.csv 'http://localhost:8080/export?q=ada&sort=name&dir=desc'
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
