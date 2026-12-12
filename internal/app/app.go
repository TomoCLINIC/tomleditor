// Package app is what tomleditor does, independent of its user interface:
// it holds the values being edited, writes them to the working tree, and
// synchronizes, commits and pushes with git.
package app

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
	"github.com/TomoCLINIC/tomleditor/internal/tomledit"
)

// Editor holds the configuration and the files of one repository.
//
// An Editor is not safe for concurrent use. The git operations in sync.go
// only use the directory and the configuration, so that a user interface
// can run them in the background and call Reload afterwards.
type Editor struct {
	// Dir is the root of the working tree.
	Dir    string
	Config *schema.Config
	Files  []*File
	// Err is why the configuration could not be loaded. Config and Files
	// are then empty.
	Err error
	// Generation changes whenever anything in the Editor changes.
	Generation int
}

// File is one file of the configuration being edited.
type File struct {
	Spec   *schema.File
	Values schema.Values
	// Err is why the file cannot be edited (missing, not TOML, values of
	// the wrong type). Values is then nil.
	Err error
	// Problems are the problems of Values. While there are problems, the
	// file is not written, so Values may differ from the file on disk.
	Problems []schema.Problem
	// WriteErr is why the last write failed.
	WriteErr error
}

// Open loads the configuration and files in dir. Errors are recorded in
// the Editor and its files rather than returned, so that the user
// interface can show them.
func Open(dir string) *Editor {
	e := &Editor{Dir: dir}
	e.Reload()
	return e
}

// Reload reads the configuration and every file again, discarding values
// that were not written.
func (e *Editor) Reload() {
	e.Generation++
	e.Config, e.Files, e.Err = nil, nil, nil
	c, err := schema.Load(e.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		err = fmt.Errorf("%w in %s", ErrNoConfig, e.Dir)
	}
	if err != nil {
		e.Err = err
		return
	}
	e.Config = c
	for i := range c.Files {
		f := &File{Spec: &c.Files[i]}
		f.Values, f.Err = readFile(e.Dir, f.Spec)
		if f.Err == nil {
			f.Problems = schema.Check(f.Spec.Fields, f.Values)
		}
		e.Files = append(e.Files, f)
	}
}

func filePath(dir string, spec *schema.File) string {
	return filepath.Join(dir, filepath.FromSlash(spec.Path))
}

func readFile(dir string, spec *schema.File) (schema.Values, error) {
	b, err := os.ReadFile(filePath(dir, spec))
	if err != nil {
		return nil, err
	}
	doc, err := tomledit.Parse(b)
	if err != nil {
		return nil, err
	}
	return doc.Read(spec.Fields)
}

// Paths returns the paths of the files, relative to Dir and separated by
// "/".
func (e *Editor) Paths() []string {
	var ps []string
	for _, f := range e.Files {
		ps = append(ps, f.Spec.Path)
	}
	return ps
}

// Unwritten reports whether some values could not be written because of
// problems.
func (e *Editor) Unwritten() bool {
	for _, f := range e.Files {
		if len(f.Problems) > 0 || f.WriteErr != nil {
			return true
		}
	}
	return false
}

// Set changes one value of a file (nil deletes it) and writes the file if
// the values have no problem.
func (e *Editor) Set(f *File, p Path, v any) {
	if f.Values == nil || !Set(f.Values, p, v) {
		return
	}
	e.changed(f)
}

// Field returns the field that describes p.
func (f *File) Field(p Path) *schema.Field {
	fields := f.Spec.Fields
	var field *schema.Field
	for _, e := range p {
		key, ok := e.(string)
		if !ok {
			continue
		}
		field = nil
		for i := range fields {
			if fields[i].Key == key {
				field = &fields[i]
				break
			}
		}
		if field == nil {
			return nil
		}
		fields = field.Items
	}
	return field
}

// AddElement appends a new element, with default values, to the
// table_array at p. It returns the index of the new element.
func (e *Editor) AddElement(f *File, p Path) int {
	field := f.Field(p)
	if f.Values == nil || field == nil || field.Type != schema.TableArray {
		return -1
	}
	cur, _ := Get(f.Values, p)
	l, _ := cur.([]schema.Values)
	l = append(slices.Clone(l), NewElement(field.Items, time.Now()))
	if !Set(f.Values, p, l) {
		return -1
	}
	e.changed(f)
	return len(l) - 1
}

// RemoveElement removes the i-th element of the table_array at p.
func (e *Editor) RemoveElement(f *File, p Path, i int) {
	if f.Values == nil {
		return
	}
	cur, _ := Get(f.Values, p)
	l, ok := cur.([]schema.Values)
	if !ok || i < 0 || i >= len(l) {
		return
	}
	if !Set(f.Values, p, slices.Delete(slices.Clone(l), i, i+1)) {
		return
	}
	e.changed(f)
}

// NewElement returns the values of a new element of a table_array: today
// for required dates, the first option for required enums, "" for other
// strings, and nothing for the rest.
func NewElement(items []schema.Field, now time.Time) schema.Values {
	vs := schema.Values{}
	for _, it := range items {
		switch {
		case it.Type == schema.Date && it.Required:
			vs[it.Key] = toml.LocalDate{Year: now.Year(), Month: int(now.Month()), Day: now.Day()}
		case it.Type == schema.Enum && it.Required && len(it.Options) > 0:
			vs[it.Key] = it.Options[0].Value
		case it.Type.IsString():
			vs[it.Key] = ""
		case it.Type == schema.Table:
			vs[it.Key] = NewElement(it.Items, now)
		}
	}
	return vs
}

func (e *Editor) changed(f *File) {
	e.Generation++
	f.Problems = schema.Check(f.Spec.Fields, f.Values)
	f.WriteErr = nil
	if len(f.Problems) > 0 {
		return
	}
	f.WriteErr = e.write(f)
}

func (e *Editor) write(f *File) error {
	name := filePath(e.Dir, f.Spec)
	before, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	doc, err := tomledit.Parse(before)
	if err != nil {
		return err
	}
	if err := doc.Apply(f.Spec.Fields, f.Values); err != nil {
		return err
	}
	after := doc.Bytes()
	if bytes.Equal(before, after) {
		return nil
	}
	return WriteFile(name, after)
}

// ProblemsAt returns the problems of the value at p.
func (f *File) ProblemsAt(p Path) []schema.Problem {
	s := p.String()
	var ps []schema.Problem
	for _, pr := range f.Problems {
		if pr.Path == s {
			ps = append(ps, pr)
		}
	}
	return ps
}

// ProblemsUnder returns the problems of the value at p and inside it.
func (f *File) ProblemsUnder(p Path) []schema.Problem {
	s := p.String()
	var ps []schema.Problem
	for _, pr := range f.Problems {
		if pr.Path == s || strings.HasPrefix(pr.Path, s+".") || strings.HasPrefix(pr.Path, s+"[") {
			ps = append(ps, pr)
		}
	}
	return ps
}

// WriteFile replaces a file through a temporary file in the same
// directory, so that it is never left half-written.
func WriteFile(name string, b []byte) error {
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), "."+filepath.Base(name)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), name); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return nil
}

// ErrNoConfig means that the directory has no configuration file.
var ErrNoConfig = errors.New("no " + schema.ConfigFile)
