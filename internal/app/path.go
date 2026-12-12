package app

import (
	"strconv"
	"strings"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// Path addresses a value inside schema.Values: each element is a key
// (string) or, inside a table_array, an index (int).
type Path []any

// String formats the path like schema.Problem.Path: news[0].title.
func (p Path) String() string {
	var b strings.Builder
	for i, e := range p {
		switch e := e.(type) {
		case int:
			b.WriteString("[" + strconv.Itoa(e) + "]")
		case string:
			if i > 0 {
				b.WriteByte('.')
			}
			b.WriteString(e)
		}
	}
	return b.String()
}

// Append returns a new path with e added.
func (p Path) Append(e any) Path {
	q := make(Path, len(p), len(p)+1)
	copy(q, p)
	return append(q, e)
}

// Get returns the value at p, and whether it exists.
func Get(vs schema.Values, p Path) (any, bool) {
	var cur any = vs
	for _, e := range p {
		switch e := e.(type) {
		case string:
			m, ok := cur.(schema.Values)
			if !ok {
				return nil, false
			}
			if cur, ok = m[e]; !ok {
				return nil, false
			}
		case int:
			l, ok := cur.([]schema.Values)
			if !ok || e < 0 || e >= len(l) {
				return nil, false
			}
			cur = l[e]
		}
	}
	return cur, true
}

// Set sets the value at p, creating missing tables on the way. A nil value
// deletes the key. It returns false if p does not lead to a table.
func Set(vs schema.Values, p Path, v any) bool {
	if len(p) == 0 {
		return false
	}
	var cur any = vs
	for i, e := range p[:len(p)-1] {
		switch e := e.(type) {
		case string:
			m, ok := cur.(schema.Values)
			if !ok {
				return false
			}
			next, ok := m[e]
			if !ok {
				if _, isIndex := p[i+1].(int); isIndex {
					return false
				}
				next = schema.Values{}
				m[e] = next
			}
			cur = next
		case int:
			l, ok := cur.([]schema.Values)
			if !ok || e < 0 || e >= len(l) {
				return false
			}
			cur = l[e]
		}
	}
	m, ok := cur.(schema.Values)
	key, isKey := p[len(p)-1].(string)
	if !ok || !isKey {
		return false
	}
	if v == nil {
		delete(m, key)
	} else {
		m[key] = v
	}
	return true
}
