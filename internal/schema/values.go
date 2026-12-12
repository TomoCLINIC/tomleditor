package schema

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/pelletier/go-toml/v2"
)

// Values are the values of fields, keyed by Field.Key. A missing key means
// the value is absent from the TOML file. Each value has the Go type of its
// field's Type:
//
//	string, text, enum, url  string
//	integer                  int64
//	bool                     bool
//	date                     toml.LocalDate
//	string_list              []string
//	integer_list             []int64
//	table                    Values
//	table_array              []Values
type Values = map[string]any

// Problem is a value that does not satisfy its field. Code is meant to be
// translated by the UI; Message is an English description.
type Problem struct {
	Path    string `json:"path"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Problem codes.
const (
	CodeWrongType    = "wrong_type"
	CodeRequired     = "required"
	CodeNotAnOption  = "not_an_option"
	CodeInvalidURL   = "invalid_url"
	CodeInvalidDate  = "invalid_date"
	CodeUnknownField = "unknown_field"
)

func (p Problem) String() string {
	return p.Path + ": " + p.Message
}

// Check reports every value that does not satisfy its field.
func Check(fields []Field, values Values) []Problem {
	var ps []Problem
	checkFields(&ps, "", fields, values)
	return ps
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

func checkFields(ps *[]Problem, prefix string, fields []Field, values Values) {
	known := map[string]bool{}
	for _, f := range fields {
		known[f.Key] = true
		at := join(prefix, f.Key)
		v, ok := values[f.Key]
		if !ok {
			if f.Required {
				*ps = append(*ps, Problem{at, CodeRequired, "is required"})
			}
			continue
		}
		f.check(ps, at, v)
	}
	var unknown []string
	for k := range values {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	slices.Sort(unknown)
	for _, k := range unknown {
		*ps = append(*ps, Problem{join(prefix, k), CodeUnknownField, "is not a field of the configuration"})
	}
}

func (f *Field) check(ps *[]Problem, at string, v any) {
	wrong := func(want string) {
		*ps = append(*ps, Problem{at, CodeWrongType, fmt.Sprintf("must be %s, not %T", want, v)})
	}
	required := func() {
		*ps = append(*ps, Problem{at, CodeRequired, "is required"})
	}
	switch f.Type {
	case String, TextType, Enum, URL:
		s, ok := v.(string)
		if !ok {
			wrong("a string")
			return
		}
		if s == "" {
			if f.Required {
				required()
			}
			return
		}
		switch f.Type {
		case Enum:
			if !slices.ContainsFunc(f.Options, func(o Option) bool { return o.Value == s }) {
				*ps = append(*ps, Problem{at, CodeNotAnOption, fmt.Sprintf("%q is not one of the options", s)})
			}
		case URL:
			if u, err := url.Parse(s); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				*ps = append(*ps, Problem{at, CodeInvalidURL, fmt.Sprintf("%q is not an http(s) URL", s)})
			}
		}
	case Integer:
		if _, ok := v.(int64); !ok {
			wrong("an integer")
		}
	case Bool:
		if _, ok := v.(bool); !ok {
			wrong("a boolean")
		}
	case Date:
		d, ok := v.(toml.LocalDate)
		if !ok {
			wrong("a date")
			return
		}
		if !validDate(d) {
			*ps = append(*ps, Problem{at, CodeInvalidDate, fmt.Sprintf("%s is not a valid date", d)})
		}
	case StringList:
		l, ok := v.([]string)
		if !ok {
			wrong("a list of strings")
			return
		}
		if f.Required && len(l) == 0 {
			required()
		}
	case IntegerList:
		l, ok := v.([]int64)
		if !ok {
			wrong("a list of integers")
			return
		}
		if f.Required && len(l) == 0 {
			required()
		}
	case Table:
		t, ok := v.(Values)
		if !ok {
			wrong("a table")
			return
		}
		checkFields(ps, at, f.Items, t)
	case TableArray:
		l, ok := v.([]Values)
		if !ok {
			wrong("a list of tables")
			return
		}
		if f.Required && len(l) == 0 {
			required()
		}
		for i, t := range l {
			checkFields(ps, at+"["+strconv.Itoa(i)+"]", f.Items, t)
		}
	}
}

func validDate(d toml.LocalDate) bool {
	t := d.AsTime(time.UTC)
	return t.Year() == d.Year && int(t.Month()) == d.Month && t.Day() == d.Day
}
