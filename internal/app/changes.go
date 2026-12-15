package app

import (
	"fmt"
	"reflect"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
	"github.com/TomoCLINIC/tomleditor/internal/tomledit"
)

// Changes tells which values of a file differ from its last commit.
type Changes struct {
	changed map[string]bool
	removed map[string]int
}

// changeKey differs for different paths, unlike Path.String.
func changeKey(p Path) string {
	return fmt.Sprintf("%#v", []any(p))
}

// Changed reports whether the value at p changed. An element of a
// table_array changed when it is new, or when any value in it changed.
func (c *Changes) Changed(p Path) bool { return c.changed[changeKey(p)] }

// Removed returns how many elements were removed from the table_array at p.
func (c *Changes) Removed(p Path) int { return c.removed[changeKey(p)] }

// Changes compares the values of f with committed, the content of the file
// in the last commit; nil means that it is not committed yet. Without
// values to compare, nothing is changed.
func (f *File) Changes(committed []byte) *Changes {
	c := &Changes{changed: map[string]bool{}, removed: map[string]int{}}
	if f.Values == nil {
		return c
	}
	old := schema.Values{}
	if committed != nil {
		doc, err := tomledit.Parse(committed)
		if err != nil {
			return c
		}
		if old, err = doc.Read(f.Spec.Fields); err != nil {
			return c
		}
	}
	c.compare(f.Spec.Fields, old, f.Values, nil, false)
	return c
}

// compare records the changes from old to cur, the values at path, and
// reports whether there is any. In a new element, every value is changed.
func (c *Changes) compare(fields []schema.Field, old, cur schema.Values, path Path, isNew bool) bool {
	found := isNew
	for i := range fields {
		f := &fields[i]
		p := path.Append(f.Key)
		a, hasA := old[f.Key]
		b, hasB := cur[f.Key]
		switch f.Type {
		case schema.Table:
			ta, _ := a.(schema.Values)
			tb, _ := b.(schema.Values)
			found = c.compare(f.Items, ta, tb, p, isNew) || found
		case schema.TableArray:
			la, _ := a.([]schema.Values)
			lb, _ := b.([]schema.Values)
			from := make([]int, len(lb))
			for j := range from {
				from[j] = -1
			}
			for i, j := range tomledit.Align(la, lb) {
				if j >= 0 {
					from[j] = i
				} else {
					c.removed[changeKey(p)]++
					found = true
				}
			}
			for j, i := range from {
				var was schema.Values
				if i >= 0 {
					was = la[i]
				}
				ep := p.Append(j)
				if c.compare(f.Items, was, lb[j], ep, i < 0) {
					c.changed[changeKey(ep)] = true
					found = true
				}
			}
		default:
			if isNew || hasA != hasB || !reflect.DeepEqual(a, b) {
				c.changed[changeKey(p)] = true
				found = true
			}
		}
	}
	return found
}
