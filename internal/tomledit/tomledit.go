// Package tomledit reads and writes the values that a schema describes in a
// TOML document, keeping its comments and layout.
//
// It wraps github.com/pelletier/go-toml/v2/unstable/edit, whose API may
// change, so that only this package has to follow it.
package tomledit

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
	"github.com/pelletier/go-toml/v2/unstable/edit"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// Document is a TOML document being edited.
type Document struct {
	d *edit.Document
}

// Parse reads a TOML document.
func Parse(b []byte) (*Document, error) {
	d, err := edit.Parse(b)
	if err != nil {
		return nil, err
	}
	return &Document{d: d}, nil
}

// Bytes returns the current source of the document. Parts that were not
// changed are byte-for-byte identical to the input of Parse.
func (d *Document) Bytes() []byte {
	return d.d.Bytes()
}

// Read returns the values of fields found in the document, with the Go
// types documented on schema.Values. Values of the document that fields do
// not describe are ignored. It is an error for a value to have a TOML type
// that does not match its field.
func (d *Document) Read(fields []schema.Field) (schema.Values, error) {
	all, _ := d.d.Get(nil)
	m, _ := all.(map[string]any)
	var errs []error
	vs := readFields(&errs, "", fields, m)
	return vs, errors.Join(errs...)
}

func readFields(errs *[]error, prefix string, fields []schema.Field, m map[string]any) schema.Values {
	vs := schema.Values{}
	for _, f := range fields {
		raw, ok := m[f.Key]
		if !ok {
			continue
		}
		at := join(prefix, f.Key)
		v, err := convert(errs, at, &f, raw)
		if err != nil {
			*errs = append(*errs, fmt.Errorf("%s: %w", at, err))
			continue
		}
		vs[f.Key] = v
	}
	return vs
}

func join(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

// convert turns a value decoded by go-toml into the Go type of its field.
func convert(errs *[]error, at string, f *schema.Field, raw any) (any, error) {
	wrong := func(want string) error {
		return fmt.Errorf("must be %s for type %s, but is %s", want, f.Type, tomlType(raw))
	}
	switch f.Type {
	case schema.String, schema.TextType, schema.Enum, schema.URL:
		if s, ok := raw.(string); ok {
			return s, nil
		}
		return nil, wrong("a string")
	case schema.Integer:
		if n, ok := raw.(int64); ok {
			return n, nil
		}
		return nil, wrong("an integer")
	case schema.Bool:
		if b, ok := raw.(bool); ok {
			return b, nil
		}
		return nil, wrong("a boolean")
	case schema.Date:
		if dt, ok := raw.(toml.LocalDate); ok {
			return dt, nil
		}
		return nil, wrong("a local date like 2026-12-01")
	case schema.StringList:
		return convertList[string](raw, wrong("an array of strings"))
	case schema.IntegerList:
		return convertList[int64](raw, wrong("an array of integers"))
	case schema.Table:
		m, ok := raw.(map[string]any)
		if !ok {
			return nil, wrong("a table")
		}
		return readFields(errs, at, f.Items, m), nil
	case schema.TableArray:
		arr, ok := raw.([]any)
		if !ok {
			return nil, wrong("an array of tables")
		}
		l := make([]schema.Values, 0, len(arr))
		for i, e := range arr {
			m, ok := e.(map[string]any)
			if !ok {
				return nil, wrong("an array of tables")
			}
			l = append(l, readFields(errs, at+"["+strconv.Itoa(i)+"]", f.Items, m))
		}
		return l, nil
	}
	return nil, fmt.Errorf("unknown type %q", f.Type)
}

func convertList[T any](raw any, wrong error) ([]T, error) {
	arr, ok := raw.([]any)
	if !ok {
		return nil, wrong
	}
	l := make([]T, 0, len(arr))
	for _, e := range arr {
		v, ok := e.(T)
		if !ok {
			return nil, wrong
		}
		l = append(l, v)
	}
	return l, nil
}

func tomlType(v any) string {
	switch v.(type) {
	case string:
		return "a string"
	case int64:
		return "an integer"
	case float64:
		return "a float"
	case bool:
		return "a boolean"
	case toml.LocalDate:
		return "a local date"
	case toml.LocalTime:
		return "a local time"
	case toml.LocalDateTime:
		return "a local date-time"
	case map[string]any:
		return "a table"
	case []any:
		return "an array"
	}
	return "an offset date-time"
}

// Apply writes values to the document. Only fields are touched: a field
// whose key is missing from values is deleted from the document, and values
// equal to the current ones are left as they are written. Arrays of tables
// are updated element by element and shrink from the end, so that the
// comments above their first element stay.
//
// values must have the Go types documented on schema.Values; use
// schema.Check before.
func (d *Document) Apply(fields []schema.Field, values schema.Values) error {
	return d.apply(nil, fields, values)
}

func (d *Document) apply(path []string, fields []schema.Field, values schema.Values) error {
	for _, f := range fields {
		p := append(slices.Clone(path), f.Key)
		v, ok := values[f.Key]
		cur, has := d.d.Get(p)
		if !ok {
			if has {
				d.d.Delete(p)
			}
			continue
		}
		var err error
		switch f.Type {
		case schema.Table:
			err = d.applyTable(p, &f, cur, has, v)
		case schema.TableArray:
			err = d.applyTableArray(p, &f, cur, has, v)
		default:
			err = d.applyValue(p, &f, cur, has, v)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", pathString(p), err)
		}
	}
	return nil
}

func (d *Document) applyValue(p []string, f *schema.Field, cur any, has bool, v any) error {
	if has {
		var errs []error
		if old, err := convert(&errs, "", f, cur); err == nil && reflect.DeepEqual(old, v) {
			return nil
		}
	}
	raw, err := d.render(f, v)
	if err != nil {
		return err
	}
	return d.d.Set(p, raw)
}

func (d *Document) applyTable(p []string, f *schema.Field, cur any, has bool, v any) error {
	t, ok := v.(schema.Values)
	if !ok {
		return fmt.Errorf("value must be schema.Values, not %T", v)
	}
	if has {
		if _, ok := cur.(map[string]any); !ok {
			return fmt.Errorf("is %s in the document, not a table", tomlType(cur))
		}
	}
	return d.apply(p, f.Items, t)
}

func (d *Document) applyTableArray(p []string, f *schema.Field, cur any, has bool, v any) error {
	list, ok := v.([]schema.Values)
	if !ok {
		return fmt.Errorf("value must be []schema.Values, not %T", v)
	}
	// at[j] is the index in the document of the element to update with
	// list[j], or -1 for a new element.
	at := make([]int, len(list))
	for j := range at {
		at[j] = -1
	}
	n := 0
	if has {
		arr, ok := cur.([]any)
		if !ok {
			return fmt.Errorf("is %s in the document, not an array of tables", tomlType(cur))
		}
		var errs []error
		old, err := convert(&errs, "", f, cur)
		if err != nil {
			return err
		}
		n = len(arr) - d.deleteRemoved(p, old.([]schema.Values), list, at)
	}
	// An empty [[header]] made below, to be filled by the first new
	// element.
	header := false
	if n == 0 && len(list) > 0 {
		if d.d.Has(p) {
			return errors.New("is an empty array in the document; delete it or add an element by hand first")
		}
		// The edit package can only append to an existing array of tables,
		// so start one with an empty [[header]] at the end of the document.
		if err := d.appendArrayHeader(p); err != nil {
			return err
		}
		header = true
	}
	for j, el := range list {
		i := at[j]
		if i < 0 {
			// The edit package cannot insert an element between others: a
			// new element goes to the end of the array, whatever its
			// position in list, so that the elements kept keep their
			// comments and the keys the configuration does not mention.
			i = n
			ep := append(slices.Clone(p), strconv.Itoa(i))
			if header {
				header = false
			} else if err := d.appendElement(ep, f.Items, el); err != nil {
				return fmt.Errorf("[%d]: %w", j, err)
			}
			n++
		}
		if err := d.apply(append(slices.Clone(p), strconv.Itoa(i)), f.Items, el); err != nil {
			return err
		}
	}
	return nil
}

// deleteRemoved deletes the elements of old that have no counterpart in
// list, sets at[j] to the index, after the deletion, of the element of old
// that list[j] updates, and returns how many it deleted. Elements equal in
// both (a longest common subsequence) are counterparts; between two of
// them, the old and new elements are paired by pairGap, so that an edited
// element is updated in place (keeping its comments and the keys the
// configuration does not mention) and only the extra old elements are
// deleted. Removing an element, say a past event, then deletes exactly that
// element.
//
// Comments directly above the first element (often the explanation of the
// whole array) are moved to the new first element. If no element is left,
// they are lost.
func (d *Document) deleteRemoved(p []string, old, list []schema.Values, at []int) int {
	pair := Align(old, list)
	first := append(slices.Clone(p), "0")
	comment, hasComment := d.d.Comment(first)
	deleted := 0
	for i := len(old) - 1; i >= 0; i-- {
		if pair[i] >= 0 {
			continue
		}
		if d.d.Delete(append(slices.Clone(p), strconv.Itoa(i))) {
			deleted++
		}
	}
	k := 0
	for _, j := range pair {
		if j >= 0 {
			at[j] = k
			k++
		}
	}
	if hasComment && comment != "" && len(pair) > 0 && pair[0] < 0 && deleted < len(old) {
		if c, ok := d.d.Comment(first); !ok || c == "" {
			// Losing the comment is better than failing the whole update.
			_ = d.d.SetComment(first, comment)
		}
	}
	return deleted
}

// Align returns, for each element of a, the index of its counterpart in b,
// or -1: either an equal element of a longest common subsequence, or,
// between two such elements, the element paired by pairGap.
func Align(a, b []schema.Values) []int {
	pair := make([]int, len(a))
	for i := range pair {
		pair[i] = -1
	}
	pi, pj := 0, 0
	for _, m := range append(lcs(a, b), [2]int{len(a), len(b)}) {
		pairGap(pair[pi:m[0]], pj, a[pi:m[0]], b[pj:m[1]])
		if m[0] < len(a) {
			pair[m[0]] = m[1]
		}
		pi, pj = m[0]+1, m[1]+1
	}
	return pair
}

// pairGap pairs the elements of a and b in order, as many as possible,
// preferring pairs that share more values, and sets pair[i] to offset plus
// the index in b of the element paired with a[i].
func pairGap(pair []int, offset int, a, b []schema.Values) {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return
	}
	// t[i][j] is the best score of a[i:] and b[j:]. A pair counts more than
	// anything its shared values add, so that as many as possible are
	// paired.
	big := 1
	for _, v := range a {
		big += len(v)
	}
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			t[i][j] = max(t[i+1][j], t[i][j+1], t[i+1][j+1]+big+shared(a[i], b[j]))
		}
	}
	for i, j := 0, 0; i < n && j < m; {
		switch t[i][j] {
		case t[i+1][j+1] + big + shared(a[i], b[j]):
			pair[i] = offset + j
			i++
			j++
		case t[i+1][j]:
			i++
		default:
			j++
		}
	}
}

// shared counts the keys with the same value in a and b.
func shared(a, b schema.Values) int {
	n := 0
	for k, v := range a {
		if w, ok := b[k]; ok && reflect.DeepEqual(v, w) {
			n++
		}
	}
	return n
}

// lcs returns the index pairs of a longest common subsequence of a and b.
func lcs(a, b []schema.Values) [][2]int {
	n, m := len(a), len(b)
	t := make([][]int, n+1)
	for i := range t {
		t[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if reflect.DeepEqual(a[i], b[j]) {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var pairs [][2]int
	for i, j := 0, 0; i < n && j < m; {
		switch {
		case reflect.DeepEqual(a[i], b[j]):
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		case t[i+1][j] >= t[i][j+1]:
			i++
		default:
			j++
		}
	}
	return pairs
}

// appendElement starts a new element of an array of tables by setting its
// first plain value; Apply then writes the rest.
func (d *Document) appendElement(ep []string, items []schema.Field, el schema.Values) error {
	for _, it := range items {
		v, ok := el[it.Key]
		if !ok || it.Type.HasItems() {
			continue
		}
		raw, err := d.render(&it, v)
		if err != nil {
			return err
		}
		return d.d.Set(append(slices.Clone(ep), it.Key), raw)
	}
	return errors.New("a new element needs at least one value that is not a table")
}

func (d *Document) appendArrayHeader(p []string) error {
	for _, k := range p {
		if _, err := strconv.Atoi(k); err == nil {
			// Inside an element of another array of tables, a header at the
			// end of the document would belong to its last element.
			return errors.New("cannot create an array of tables inside another array of tables")
		}
	}
	src := d.d.Bytes()
	eol := d.eol()
	var b bytes.Buffer
	b.Write(src)
	if len(src) > 0 {
		if !bytes.HasSuffix(src, []byte("\n")) {
			b.Write(eol)
		}
		b.Write(eol)
	}
	b.WriteString("[[" + keyPath(p) + "]]")
	b.Write(eol)
	nd, err := edit.Parse(b.Bytes())
	if err != nil {
		return err
	}
	d.d = nd
	return nil
}

func (d *Document) eol() []byte {
	if bytes.Contains(d.d.Bytes(), []byte("\r\n")) {
		return []byte("\r\n")
	}
	return []byte("\n")
}

var bareKey = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func keyPath(p []string) string {
	parts := make([]string, len(p))
	for i, k := range p {
		if bareKey.MatchString(k) {
			parts[i] = k
		} else {
			parts[i] = basicString(k)
		}
	}
	return strings.Join(parts, ".")
}

func pathString(p []string) string {
	var b strings.Builder
	for i, k := range p {
		if _, err := strconv.Atoi(k); err == nil && i > 0 {
			b.WriteString("[" + k + "]")
			continue
		}
		if i > 0 {
			b.WriteString(".")
		}
		b.WriteString(k)
	}
	return b.String()
}

// render returns the TOML representation of a value. Strings use double
// quotes, as people editing the files by hand are told to.
func (d *Document) render(f *schema.Field, v any) (unstable.RawMessage, error) {
	wrong := func() (unstable.RawMessage, error) {
		return nil, fmt.Errorf("value of type %s must not be %T", f.Type, v)
	}
	switch f.Type {
	case schema.String, schema.TextType, schema.Enum, schema.URL:
		s, ok := v.(string)
		if !ok {
			return wrong()
		}
		if strings.Contains(s, "\n") && !bytes.Equal(d.eol(), []byte("\r\n")) {
			return unstable.RawMessage(multilineString(s)), nil
		}
		return unstable.RawMessage(basicString(s)), nil
	case schema.Integer:
		n, ok := v.(int64)
		if !ok {
			return wrong()
		}
		return unstable.RawMessage(strconv.FormatInt(n, 10)), nil
	case schema.Bool:
		b, ok := v.(bool)
		if !ok {
			return wrong()
		}
		return unstable.RawMessage(strconv.FormatBool(b)), nil
	case schema.Date:
		dt, ok := v.(toml.LocalDate)
		if !ok {
			return wrong()
		}
		return unstable.RawMessage(dt.String()), nil
	case schema.IntegerList:
		l, ok := v.([]int64)
		if !ok {
			return wrong()
		}
		parts := make([]string, len(l))
		for i, n := range l {
			parts[i] = strconv.FormatInt(n, 10)
		}
		return unstable.RawMessage("[" + strings.Join(parts, ", ") + "]"), nil
	case schema.StringList:
		l, ok := v.([]string)
		if !ok {
			return wrong()
		}
		if len(l) == 0 {
			return unstable.RawMessage("[]"), nil
		}
		// One element per line, like the arrays people write by hand.
		eol := string(d.eol())
		var b strings.Builder
		b.WriteString("[" + eol)
		for _, s := range l {
			b.WriteString("  " + basicString(s) + "," + eol)
		}
		b.WriteString("]")
		return unstable.RawMessage(b.String()), nil
	}
	return wrong()
}

// basicString renders s as a TOML basic string ("...").
func basicString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\t':
			b.WriteString(`\t`)
		case '\n':
			b.WriteString(`\n`)
		case '\f':
			b.WriteString(`\f`)
		case '\r':
			b.WriteString(`\r`)
		default:
			writeRune(&b, r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// multilineString renders s as a TOML multi-line basic string ("""...""").
func multilineString(s string) string {
	var b strings.Builder
	b.WriteString("\"\"\"\n")
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n', '\t':
			b.WriteRune(r)
		case '\r':
			b.WriteString(`\r`)
		default:
			writeRune(&b, r)
		}
	}
	b.WriteString(`"""`)
	return b.String()
}

func writeRune(b *strings.Builder, r rune) {
	if r < 0x20 || r == 0x7f {
		fmt.Fprintf(b, `\u%04X`, r)
		return
	}
	b.WriteRune(r)
}
