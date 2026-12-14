package main

import (
	"fmt"
	"strconv"
	"strings"
)

// ColumnType is the kind of values a column holds. It only changes how
// a column is sorted and aligned, never how its cells are shown.
type ColumnType int

// Column types, detected by detectType.
const (
	TypeText   ColumnType = iota // any text; the zero value
	TypeNumber                   // every value is a number for parseNumber
)

// String returns the name of t, such as "text", for logs and test
// messages, or "ColumnType(N)" for a value that is not a known type.
func (t ColumnType) String() string {
	switch t {
	case TypeText:
		return "text"
	case TypeNumber:
		return "number"
	}

	return fmt.Sprintf("ColumnType(%d)", int(t))
}

// parseNumber reports whether s is a number and returns its value.
// Spaces around s are ignored. A number is an optional sign, + or -,
// followed by ASCII digits and, optionally, a decimal separator (a
// point or a comma) followed by more digits: "42", "-3", "3.14" and
// "3,14" are numbers. Thousands separators, exponents, NaN, Inf and
// leading zeros are not: "0202" is a code, not a number, although "0"
// and "0,5" are. The bool is false if s is not a number or is out of range.
func parseNumber(s string) (float64, bool) {
	body := strings.TrimSpace(s)

	var negative bool
	if rest, found := strings.CutPrefix(body, "-"); found {
		body = rest
		negative = true
	} else if rest, found := strings.CutPrefix(body, "+"); found {
		body = rest
	}

	intPart := body
	var frac string
	var hasFrac bool

	if i := strings.IndexAny(body, ".,"); i != -1 {
		intPart, frac = body[:i], body[i+1:]
		hasFrac = true
	}

	if !isDigits(intPart) || (hasFrac && !isDigits(frac)) {
		return 0, false
	}

	if len(intPart) > 1 && intPart[0] == '0' {
		return 0, false
	}

	// ParseFloat only takes a point as decimal separator.
	number := intPart
	if hasFrac {
		number += "." + frac
	}

	f, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return 0, false
	}

	if negative {
		f = -f
	}

	return f, true
}

// isDigits reports whether s is not empty and has only ASCII digits,
// 0 to 9. Digits from other scripts, such as Arabic-Indic, are not
// accepted, since strconv.ParseFloat could not convert them.
func isDigits(s string) bool {
	if s == "" {
		return false
	}

	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}

	return true
}

// detectType returns the type shared by every non-empty value in
// values, the cells of one column. Empty cells and cells with only
// spaces are skipped. A column with no values left is TypeText, and
// so is one where any value is not a number for parseNumber.
func detectType(values []string) ColumnType {
	var found bool

	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			continue
		}

		found = true

		if _, ok := parseNumber(value); !ok {
			return TypeText
		}
	}

	if found {
		return TypeNumber
	}

	return TypeText
}
