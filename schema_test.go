package main

import (
	"strings"
	"testing"
)

func TestColumnTypeString(t *testing.T) {
	tests := []struct {
		typ  ColumnType
		want string
	}{
		{typ: TypeText, want: "text"},
		{typ: TypeNumber, want: "number"},
		{typ: ColumnType(99), want: "ColumnType(99)"},
	}

	for _, tt := range tests {
		if got := tt.typ.String(); got != tt.want {
			t.Errorf("ColumnType(%d).String() = %q, want %q", int(tt.typ), got, tt.want)
		}
	}
}

func TestColumnTypeZeroValueIsText(t *testing.T) {
	var typ ColumnType
	if typ != TypeText {
		t.Errorf("zero ColumnType = %v, want %v", typ, TypeText)
	}
}

func TestParseNumber(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		want   float64
		wantOK bool
	}{
		{name: "integer", input: "42", want: 42, wantOK: true},
		{name: "zero", input: "0", want: 0, wantOK: true},
		{name: "negative", input: "-3", want: -3, wantOK: true},
		{name: "explicit plus", input: "+7", want: 7, wantOK: true},
		{name: "negative zero", input: "-0", want: 0, wantOK: true},
		{name: "decimal point", input: "3.14", want: 3.14, wantOK: true},
		{name: "decimal comma", input: "3,14", want: 3.14, wantOK: true},
		{name: "zero with decimals", input: "0,5", want: 0.5, wantOK: true},
		{name: "negative decimal", input: "-0.25", want: -0.25, wantOK: true},
		{name: "surrounding spaces", input: "  12 ", want: 12, wantOK: true},
		{name: "big integer", input: "1234567890", want: 1234567890, wantOK: true},

		{name: "empty", input: ""},
		{name: "only spaces", input: "   "},
		{name: "leading zero", input: "0202"},
		{name: "leading zero with decimals", input: "00,5"},
		{name: "double zero", input: "00"},
		{name: "signed leading zero", input: "-007"},
		{name: "thousands and decimals", input: "1.234,56"},
		{name: "two separators", input: "1,234.5"},
		{name: "two points", input: "1.2.3"},
		{name: "no integer part", input: ".5"},
		{name: "no decimals", input: "5."},
		{name: "only sign", input: "-"},
		{name: "double sign", input: "--1"},
		{name: "exponent", input: "1e5"},
		{name: "hexadecimal", input: "0x1F"},
		{name: "underscore", input: "1_000"},
		{name: "NaN", input: "NaN"},
		{name: "infinity", input: "Inf"},
		{name: "percent", input: "50%"},
		{name: "currency", input: "10€"},
		{name: "inner space", input: "1 000"},
		{name: "letters", input: "abc"},
		{name: "version", input: "3.20.1"},
		{name: "non-ASCII digits", input: "٣"},
		{name: "out of range", input: "1" + strings.Repeat("0", 400)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseNumber(tt.input)

			if ok != tt.wantOK {
				t.Fatalf("parseNumber(%q) ok = %v, want %v", tt.input, ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("parseNumber(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestDetectType(t *testing.T) {
	tests := []struct {
		name   string
		values []string
		want   ColumnType
	}{
		{name: "all numbers", values: []string{"1", "-2", "3,5", "4.25"}, want: TypeNumber},
		{name: "numbers with empty cells", values: []string{"", "1", "  ", "2"}, want: TypeNumber},
		{name: "numbers with spaces", values: []string{" 1", "2 "}, want: TypeNumber},
		{name: "one value that is not a number", values: []string{"1", "2", "n/a"}, want: TypeText},
		{name: "codes with leading zeros", values: []string{"0202", "0387", "1200"}, want: TypeText},
		{name: "text", values: []string{"master", "develop"}, want: TypeText},
		{name: "only empty cells", values: []string{"", " ", ""}, want: TypeText},
		{name: "no values", values: nil, want: TypeText},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := detectType(tt.values); got != tt.want {
				t.Errorf("detectType(%q) = %v, want %v", tt.values, got, tt.want)
			}
		})
	}
}
