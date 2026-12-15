package ui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

type rowKind int

const (
	// rowValue edits one value.
	rowValue rowKind = iota
	// rowHeading titles a table or a table_array.
	rowHeading
	// rowElement titles one element of a table_array, with a button to
	// remove it.
	rowElement
	// rowAdd has a button to add an element to a table_array.
	rowAdd
)

// rowSpec is one row of the form. The form of a file is flat: tables and
// arrays of tables are shown as headings followed by their values,
// indented.
type rowSpec struct {
	kind  rowKind
	level int
	label string
	help  string
	field *schema.Field
	// path is the value of a rowValue, the element of a rowElement, or the
	// array of a rowHeading or rowAdd.
	path app.Path
	// index is the element of a rowElement.
	index int
	// changed marks a value or an element that is not saved yet, or an
	// array with removed elements.
	changed bool
}

// markChanges sets changed of rows, and tells in the heading of an array how
// many elements were removed.
func markChanges(rows []rowSpec, c *app.Changes, removed func(n int) string) {
	for i := range rows {
		r := &rows[i]
		switch r.kind {
		case rowValue, rowElement:
			r.changed = c.Changed(r.path)
		case rowHeading:
			if n := c.Removed(r.path); n > 0 {
				r.changed = true
				r.label += removed(n)
			}
		}
	}
}

// key identifies what a row shows, so that a row widget reused for
// another value resets its input.
func (r *rowSpec) key() string {
	return fmt.Sprintf("%d:%#v", r.kind, []any(r.path))
}

func label(f *schema.Field, lang string) string {
	if s := f.Label.Get(lang); s != "" {
		return s
	}
	return f.Key
}

// buildRows lists the rows of the form of a file.
func buildRows(f *app.File, lang string) []rowSpec {
	var rows []rowSpec
	var walk func(fields []schema.Field, vs schema.Values, path app.Path, level int)
	walk = func(fields []schema.Field, vs schema.Values, path app.Path, level int) {
		for i := range fields {
			field := &fields[i]
			p := path.Append(field.Key)
			base := rowSpec{level: level, label: label(field, lang), help: field.Help.Get(lang), field: field, path: p}
			switch field.Type {
			case schema.Table:
				h := base
				h.kind = rowHeading
				rows = append(rows, h)
				sub, _ := vs[field.Key].(schema.Values)
				if sub == nil {
					sub = schema.Values{}
				}
				walk(field.Items, sub, p, level+1)
			case schema.TableArray:
				h := base
				h.kind = rowHeading
				rows = append(rows, h)
				elems, _ := vs[field.Key].([]schema.Values)
				for _, idx := range displayOrder(field, elems) {
					e := base
					e.kind = rowElement
					e.level = level + 1
					e.path = p.Append(idx)
					e.index = idx
					e.label = summary(field, elems[idx], lang)
					e.help = ""
					rows = append(rows, e)
					walk(field.Items, elems[idx], e.path, level+2)
				}
				a := base
				a.kind = rowAdd
				a.level = level + 1
				a.help = ""
				rows = append(rows, a)
			default:
				rows = append(rows, base)
			}
		}
	}
	walk(f.Spec.Fields, f.Values, nil, 0)
	return rows
}

// displayOrder returns the indices of elems in the order of field.Sort.
// The file keeps its own order.
func displayOrder(field *schema.Field, elems []schema.Values) []int {
	idx := make([]int, len(elems))
	for i := range idx {
		idx[i] = i
	}
	if field.Sort == nil {
		return idx
	}
	key := field.Sort.Key
	slices.SortStableFunc(idx, func(a, b int) int {
		c := compareValues(elems[a][key], elems[b][key])
		if field.Sort.Order == "desc" {
			return -c
		}
		return c
	})
	return idx
}

func compareValues(a, b any) int {
	// Missing values come last.
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return 1
	case b == nil:
		return -1
	}
	switch a := a.(type) {
	case string:
		if b, ok := b.(string); ok {
			return strings.Compare(a, b)
		}
	case int64:
		if b, ok := b.(int64); ok {
			return cmp.Compare(a, b)
		}
	case bool:
		if b, ok := b.(bool); ok {
			return cmp.Compare(boolInt(a), boolInt(b))
		}
	case toml.LocalDate:
		if b, ok := b.(toml.LocalDate); ok {
			return strings.Compare(a.String(), b.String())
		}
	}
	return 0
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// summary is the title of an element: its first few plain values.
func summary(field *schema.Field, elem schema.Values, lang string) string {
	var parts []string
	for i := range field.Items {
		it := &field.Items[i]
		v, ok := elem[it.Key]
		if !ok || it.Type.HasItems() || it.Type.IsList() || it.Type == schema.TextType {
			continue
		}
		s := formatValue(it, v, true)
		if it.Type == schema.Enum {
			s = optionLabel(it, s, lang)
		}
		if it.Type == schema.Bool {
			continue
		}
		if s == "" {
			continue
		}
		parts = append(parts, s)
		if len(parts) == 3 {
			break
		}
	}
	s := strings.Join(parts, "  ")
	if len([]rune(s)) > 60 {
		s = string([]rune(s)[:60]) + "…"
	}
	if s == "" {
		return label(field, lang)
	}
	return s
}

func optionLabel(f *schema.Field, value, lang string) string {
	for _, o := range f.Options {
		if o.Value == value {
			// The value is written in the language of the site, so it is a
			// better fallback than a label in another language.
			if s, ok := o.Label.Lookup(lang); ok && s != "" {
				return s
			}
			return o.Value
		}
	}
	return value
}
