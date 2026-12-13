package ui

import (
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// formatValue returns the text shown in a text input for a value.
func formatValue(f *schema.Field, v any, ok bool) string {
	if !ok {
		return ""
	}
	switch v := v.(type) {
	case string:
		return v
	case int64:
		return strconv.FormatInt(v, 10)
	case toml.LocalDate:
		return v.String()
	case []string:
		return strings.Join(v, "\n")
	case []int64:
		parts := make([]string, len(v))
		for i, n := range v {
			parts[i] = strconv.FormatInt(n, 10)
		}
		return strings.Join(parts, ", ")
	}
	return ""
}

// parseError is the reason a text cannot be turned into a value; it is a
// message key.
type parseError string

const (
	errInteger     parseError = "parse.integer"
	errDate        parseError = "parse.date"
	errIntegerList parseError = "parse.integer_list"
)

// parseValue turns the text of a text input into a value of the field. A
// nil value means that the key is removed from the file.
func parseValue(f *schema.Field, s string) (any, parseError) {
	switch f.Type {
	case schema.String, schema.Enum, schema.URL:
		return strings.TrimSpace(s), ""
	case schema.TextType:
		return strings.TrimRight(s, " \t\r\n"), ""
	case schema.Integer:
		s = strings.TrimSpace(toHalfWidth(s))
		if s == "" {
			return nil, ""
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, errInteger
		}
		return n, ""
	case schema.Date:
		s = strings.TrimSpace(toHalfWidth(s))
		if s == "" {
			return nil, ""
		}
		// Accept 2026/1/9 as well as 2026-01-09.
		s = strings.ReplaceAll(s, "/", "-")
		t, err := time.Parse("2006-1-2", s)
		if err != nil {
			return nil, errDate
		}
		return toml.LocalDate{Year: t.Year(), Month: int(t.Month()), Day: t.Day()}, ""
	case schema.StringList:
		l := []string{}
		for _, line := range strings.Split(s, "\n") {
			if line = strings.TrimSpace(line); line != "" {
				l = append(l, line)
			}
		}
		return l, ""
	case schema.IntegerList:
		l := []int64{}
		for _, part := range strings.FieldsFunc(toHalfWidth(s), func(r rune) bool {
			return r == ',' || r == '、' || unicode.IsSpace(r)
		}) {
			n, err := strconv.ParseInt(part, 10, 64)
			if err != nil {
				return nil, errIntegerList
			}
			l = append(l, n)
		}
		return l, ""
	}
	return nil, ""
}

// toHalfWidth turns full-width digits and signs, as typed with a Japanese
// input method, into ASCII.
func toHalfWidth(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= '０' && r <= '９':
			return r - '０' + '0'
		case r == '－' || r == 'ー':
			return '-'
		case r == '／':
			return '/'
		case r == '，':
			return ','
		case r == '　':
			return ' '
		}
		return r
	}, s)
}
