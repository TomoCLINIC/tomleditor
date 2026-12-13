package schema

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// DecodeJSON decodes values written as JSON, as `tomleditor-core get`
// prints them: dates are "YYYY-MM-DD" strings, and null is the same as a
// missing key. Values that cannot be converted to the type of their field
// are reported as problems; keys that are not fields are kept, so that Check
// reports them.
func DecodeJSON(fields []Field, b []byte) (Values, []Problem, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var raw map[string]any
	if err := dec.Decode(&raw); err != nil {
		return nil, nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, nil, errors.New("unexpected data after the JSON object")
	}
	var ps []Problem
	vs := fromJSON(&ps, "", fields, raw)
	slices.SortFunc(ps, func(a, b Problem) int { return strings.Compare(a.Path, b.Path) })
	return vs, ps, nil
}

func fromJSON(ps *[]Problem, prefix string, fields []Field, raw map[string]any) Values {
	byKey := map[string]*Field{}
	for i := range fields {
		byKey[fields[i].Key] = &fields[i]
	}
	vs := Values{}
	for k, r := range raw {
		if r == nil {
			continue
		}
		f, ok := byKey[k]
		if !ok {
			vs[k] = r
			continue
		}
		at := join(prefix, k)
		if v, ok := f.fromJSON(ps, at, r); ok {
			vs[k] = v
		}
	}
	return vs
}

func (f *Field) fromJSON(ps *[]Problem, at string, r any) (any, bool) {
	wrong := func(want string) (any, bool) {
		*ps = append(*ps, Problem{at, CodeWrongType, fmt.Sprintf("must be %s in JSON", want)})
		return nil, false
	}
	switch f.Type {
	case String, TextType, Enum, URL:
		if s, ok := r.(string); ok {
			return s, true
		}
		return wrong("a string")
	case Integer:
		if n, ok := jsonInt(r); ok {
			return n, true
		}
		return wrong("an integer")
	case Bool:
		if b, ok := r.(bool); ok {
			return b, true
		}
		return wrong("a boolean")
	case Date:
		s, ok := r.(string)
		if !ok {
			return wrong(`a date string like "2026-12-01"`)
		}
		var d toml.LocalDate
		if err := d.UnmarshalText([]byte(s)); err != nil || !validDate(d) {
			*ps = append(*ps, Problem{at, CodeInvalidDate, fmt.Sprintf("%q is not a date like 2026-12-01", s)})
			return nil, false
		}
		return d, true
	case StringList:
		arr, ok := r.([]any)
		if !ok {
			return wrong("an array of strings")
		}
		l := make([]string, 0, len(arr))
		for _, e := range arr {
			s, ok := e.(string)
			if !ok {
				return wrong("an array of strings")
			}
			l = append(l, s)
		}
		return l, true
	case IntegerList:
		arr, ok := r.([]any)
		if !ok {
			return wrong("an array of integers")
		}
		l := make([]int64, 0, len(arr))
		for _, e := range arr {
			n, ok := jsonInt(e)
			if !ok {
				return wrong("an array of integers")
			}
			l = append(l, n)
		}
		return l, true
	case Table:
		m, ok := r.(map[string]any)
		if !ok {
			return wrong("an object")
		}
		return fromJSON(ps, at, f.Items, m), true
	case TableArray:
		arr, ok := r.([]any)
		if !ok {
			return wrong("an array of objects")
		}
		l := make([]Values, 0, len(arr))
		for i, e := range arr {
			m, ok := e.(map[string]any)
			if !ok {
				return wrong("an array of objects")
			}
			l = append(l, fromJSON(ps, at+"["+strconv.Itoa(i)+"]", f.Items, m))
		}
		return l, true
	}
	return wrong("a known type")
}

func jsonInt(r any) (int64, bool) {
	n, ok := r.(json.Number)
	if !ok {
		return 0, false
	}
	i, err := n.Int64()
	return i, err == nil
}
