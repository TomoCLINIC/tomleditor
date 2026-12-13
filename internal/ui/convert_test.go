package ui

import (
	"reflect"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

func TestParseValue(t *testing.T) {
	tests := []struct {
		typ  schema.Type
		in   string
		want any
		err  parseError
	}{
		{schema.String, "  a b ", "a b", ""},
		{schema.TextType, "a\nb\n\n", "a\nb", ""},
		{schema.Integer, "１２", int64(12), ""},
		{schema.Integer, "", nil, ""},
		{schema.Integer, "1.5", nil, errInteger},
		{schema.Date, "2027/1/9", toml.LocalDate{Year: 2027, Month: 1, Day: 9}, ""},
		{schema.Date, "２０２７－０１－０９", toml.LocalDate{Year: 2027, Month: 1, Day: 9}, ""},
		{schema.Date, "2027-02-30", nil, errDate},
		{schema.Date, " ", nil, ""},
		{schema.StringList, "a\n\n b \n", []string{"a", "b"}, ""},
		{schema.StringList, "", []string{}, ""},
		{schema.IntegerList, "1, 3、５ 7", []int64{1, 3, 5, 7}, ""},
		{schema.IntegerList, "1, x", nil, errIntegerList},
	}
	for _, tt := range tests {
		f := &schema.Field{Type: tt.typ}
		got, err := parseValue(f, tt.in)
		if !reflect.DeepEqual(got, tt.want) || err != tt.err {
			t.Errorf("parseValue(%s, %q) = %#v, %q; want %#v, %q", tt.typ, tt.in, got, err, tt.want, tt.err)
		}
		if tt.err == "" && tt.want != nil {
			// Formatting and parsing again gives the same value.
			again, _ := parseValue(f, formatValue(f, got, true))
			if !reflect.DeepEqual(again, got) {
				t.Errorf("round trip of %#v gave %#v", got, again)
			}
		}
	}
}
