// Package schema reads and validates the tomleditor configuration file,
// which describes which values of which TOML files can be edited and how.
package schema

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// ConfigFile is the name of the configuration file at the root of the
// target repository.
const ConfigFile = "_tomleditor.toml"

// Config is the whole configuration file.
type Config struct {
	Repository Repository `toml:"repository" json:"repository"`
	// Actions are what the user can do besides editing. Those of type
	// "button", if any, are added after the standard buttons of the toolbar.
	Actions []Action `toml:"action" json:"actions,omitempty"`
	Files   []File   `toml:"file" json:"files"`
}

// Repository describes the Git repository holding the files.
type Repository struct {
	// Branch is the branch to edit and push. Defaults to "main".
	Branch string `toml:"branch" json:"branch"`
}

// ActionButton is the type of the actions shown as a button of the toolbar.
const ActionButton = "button"

// Action runs commands at the root of the repository.
type Action struct {
	// Type is how the action is started. Only ActionButton for now.
	Type  string `toml:"type" json:"type"`
	Label Text   `toml:"label" json:"label"`
	// Run are the commands, each one a program and its arguments. They run
	// in order, without a shell, until one fails.
	Run [][]string `toml:"run" json:"run"`
	// OnError are the commands to clean up with when one of Run fails.
	OnError [][]string `toml:"on_error" json:"on_error,omitempty"`
	// Style is "" (normal), "primary" or "danger".
	Style string `toml:"style" json:"style,omitempty"`
	// When is when the button can be pressed: "" (always), "changed" (some
	// files have changes not committed) or "unpublished" (everything is
	// committed, but not pushed).
	When string `toml:"when" json:"when,omitempty"`
	// Confirm is a question to ask before running.
	Confirm Text `toml:"confirm" json:"confirm,omitempty"`
	// Output shows what the commands wrote.
	Output bool `toml:"output" json:"output,omitempty"`
	// DiscardInputs allows pressing the button while some inputs have
	// problems, and so are not written to the files. They are discarded.
	DiscardInputs bool `toml:"discard_inputs" json:"discard_inputs,omitempty"`
}

// Commits reports whether the action runs git commit.
func (a *Action) Commits() bool {
	return slices.ContainsFunc(a.Run, func(args []string) bool {
		return len(args) > 1 && args[0] == "git" && args[1] == "commit"
	})
}

func (a *Action) validate(where string) []error {
	var errs []error
	if a.Type != ActionButton {
		errs = append(errs, fmt.Errorf("%s: type must be %s, not %q", where, ActionButton, a.Type))
	}
	if a.Label.Get("en") == "" {
		errs = append(errs, fmt.Errorf("%s: label is empty", where))
	}
	if len(a.Run) == 0 {
		errs = append(errs, fmt.Errorf("%s: run is empty", where))
	}
	for _, args := range slices.Concat(a.Run, a.OnError) {
		if len(args) == 0 || args[0] == "" {
			errs = append(errs, fmt.Errorf("%s: a command is empty", where))
		}
	}
	if !slices.Contains([]string{"", "primary", "danger"}, a.Style) {
		errs = append(errs, fmt.Errorf("%s: style must be primary or danger, not %q", where, a.Style))
	}
	if !slices.Contains([]string{"", "changed", "unpublished"}, a.When) {
		errs = append(errs, fmt.Errorf("%s: when must be changed or unpublished, not %q", where, a.When))
	}
	return errs
}

// File is one editable TOML file, shown as one screen.
type File struct {
	// Path is relative to the repository root, separated by "/".
	Path   string  `toml:"path" json:"path"`
	Label  Text    `toml:"label" json:"label,omitempty"`
	Help   Text    `toml:"help" json:"help,omitempty"`
	Fields []Field `toml:"field" json:"fields"`
}

// Field is one editable value. Values of the file that no field describes
// are left untouched.
type Field struct {
	Key         string   `toml:"key" json:"key"`
	Type        Type     `toml:"type" json:"type"`
	Label       Text     `toml:"label" json:"label,omitempty"`
	Help        Text     `toml:"help" json:"help,omitempty"`
	Placeholder Text     `toml:"placeholder" json:"placeholder,omitempty"`
	Required    bool     `toml:"required" json:"required,omitempty"`
	Options     []Option `toml:"-" json:"options,omitempty"`
	// RawOptions is options as written in the file: each one is either a
	// plain string or a table with value and label.
	RawOptions []any `toml:"options" json:"-"`
	// Items describes the values inside a table, or inside each element of
	// an array of tables.
	Items []Field `toml:"item" json:"items,omitempty"`
	// Sort is the order the UI shows the elements of an array of tables in.
	Sort *Sort `toml:"sort" json:"sort,omitempty"`
}

// Sort orders the elements of an array of tables by one of their values.
type Sort struct {
	Key   string `toml:"key" json:"key"`
	Order string `toml:"order" json:"order"` // "asc" (default) or "desc"
}

// Option is one choice of an enum field. In the configuration file it is
// either a plain string, or a table with value and label (the value is what
// is written to the TOML file, the label what the UI shows).
type Option struct {
	Value string `toml:"value" json:"value"`
	Label Text   `toml:"label" json:"label,omitempty"`
}

func decodeOptions(where string, raw []any) ([]Option, error) {
	opts := make([]Option, 0, len(raw))
	for i, r := range raw {
		switch v := r.(type) {
		case string:
			opts = append(opts, Option{Value: v})
		case map[string]any:
			var o Option
			for k, x := range v {
				switch k {
				case "value":
					s, ok := x.(string)
					if !ok {
						return nil, fmt.Errorf("%s: options[%d]: value must be a string", where, i)
					}
					o.Value = s
				case "label":
					t, err := decodeText(x)
					if err != nil {
						return nil, fmt.Errorf("%s: options[%d]: label: %w", where, i, err)
					}
					o.Label = t
				default:
					return nil, fmt.Errorf("%s: options[%d]: unknown key %q", where, i, k)
				}
			}
			opts = append(opts, o)
		default:
			return nil, fmt.Errorf("%s: options[%d] must be a string or a table", where, i)
		}
	}
	return opts, nil
}

func decodeText(x any) (Text, error) {
	m, ok := x.(map[string]any)
	if !ok {
		return nil, errors.New("must be a table like { ja = \"...\", en = \"...\" }")
	}
	t := Text{}
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s must be a string", k)
		}
		t[k] = s
	}
	return t, nil
}

func normalizeOptions(where string, fields []Field) error {
	var errs []error
	for i := range fields {
		f := &fields[i]
		at := where + ": " + f.Key
		if f.RawOptions != nil {
			opts, err := decodeOptions(at, f.RawOptions)
			if err != nil {
				errs = append(errs, err)
			}
			f.Options = opts
			f.RawOptions = nil
		}
		if err := normalizeOptions(at, f.Items); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Load reads the configuration file at the root of dir.
func Load(dir string) (*Config, error) {
	return LoadFile(filepath.Join(dir, ConfigFile))
}

// LoadFile reads and validates a configuration file.
func LoadFile(name string) (*Config, error) {
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	c, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return c, nil
}

// Parse decodes and validates a configuration file. Unknown keys are errors,
// so that typos do not go unnoticed.
func Parse(b []byte) (*Config, error) {
	var c Config
	dec := toml.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		var sme *toml.StrictMissingError
		if errors.As(err, &sme) {
			return nil, errors.New(sme.String())
		}
		return nil, err
	}
	var errs []error
	for _, f := range c.Files {
		errs = append(errs, normalizeOptions(f.Path, f.Fields))
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	if c.Repository.Branch == "" {
		c.Repository.Branch = "main"
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	return &c, nil
}

// Validate reports every mistake in the configuration.
func (c *Config) Validate() error {
	var errs []error
	if len(c.Files) == 0 {
		errs = append(errs, errors.New("no [[file]]"))
	}
	for i := range c.Actions {
		errs = append(errs, c.Actions[i].validate(fmt.Sprintf("action[%d]", i))...)
	}
	paths := map[string]bool{}
	for i, f := range c.Files {
		where := fmt.Sprintf("file[%d]", i)
		switch {
		case f.Path == "":
			errs = append(errs, fmt.Errorf("%s: path is empty", where))
		case !filepath.IsLocal(filepath.FromSlash(f.Path)) || path.Clean(f.Path) != f.Path:
			errs = append(errs, fmt.Errorf("%s: path %q must be a clean path inside the repository", where, f.Path))
		case paths[f.Path]:
			errs = append(errs, fmt.Errorf("%s: path %q appears twice", where, f.Path))
		}
		paths[f.Path] = true
		if f.Path != "" {
			where = f.Path
		}
		if len(f.Fields) == 0 {
			errs = append(errs, fmt.Errorf("%s: no [[file.field]]", where))
		}
		errs = append(errs, validateFields(where, f.Fields)...)
	}
	return errors.Join(errs...)
}

func validateFields(where string, fields []Field) []error {
	var errs []error
	keys := map[string]bool{}
	for i, f := range fields {
		at := fmt.Sprintf("%s: field[%d]", where, i)
		if f.Key != "" {
			at = where + ": " + f.Key
		}
		if f.Key == "" {
			errs = append(errs, fmt.Errorf("%s: key is empty", at))
		} else if keys[f.Key] {
			errs = append(errs, fmt.Errorf("%s: key appears twice", at))
		}
		keys[f.Key] = true

		if !f.Type.valid() {
			errs = append(errs, fmt.Errorf("%s: unknown type %q (one of %s)", at, f.Type, strings.Join(typeNames(), ", ")))
			continue
		}
		if f.Type == Enum {
			if len(f.Options) == 0 {
				errs = append(errs, fmt.Errorf("%s: enum needs options", at))
			}
			seen := map[string]bool{}
			for _, o := range f.Options {
				if seen[o.Value] {
					errs = append(errs, fmt.Errorf("%s: option %q appears twice", at, o.Value))
				}
				seen[o.Value] = true
			}
		} else if len(f.Options) > 0 {
			errs = append(errs, fmt.Errorf("%s: options are only for enum", at))
		}
		if f.Type.HasItems() {
			if len(f.Items) == 0 {
				errs = append(errs, fmt.Errorf("%s: %s needs items", at, f.Type))
			}
			errs = append(errs, validateFields(where+": "+f.Key, f.Items)...)
		} else if len(f.Items) > 0 {
			errs = append(errs, fmt.Errorf("%s: items are only for table and table_array", at))
		}
		if f.Sort != nil {
			if f.Type != TableArray {
				errs = append(errs, fmt.Errorf("%s: sort is only for table_array", at))
			} else {
				if !hasScalarItem(f.Items, f.Sort.Key) {
					errs = append(errs, fmt.Errorf("%s: sort key %q is not one of its items", at, f.Sort.Key))
				}
				if f.Sort.Order != "" && f.Sort.Order != "asc" && f.Sort.Order != "desc" {
					errs = append(errs, fmt.Errorf("%s: sort order must be asc or desc, not %q", at, f.Sort.Order))
				}
			}
		}
	}
	return errs
}

func hasScalarItem(items []Field, key string) bool {
	for _, it := range items {
		if it.Key == key {
			return !it.Type.HasItems() && !it.Type.IsList()
		}
	}
	return false
}
