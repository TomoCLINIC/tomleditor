package schema

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestLoadExample(t *testing.T) {
	c, err := Load("../../examples/site")
	if err != nil {
		t.Fatal(err)
	}
	if c.Repository.Branch != "main" || len(c.Files) != 3 {
		t.Fatalf("unexpected config: %+v", c)
	}
	if len(c.Actions) != 1 {
		t.Fatalf("buttons = %+v", c.Actions)
	}
	if b := c.Actions[0]; b.Commits() || b.When != "changed" || b.Label.Get("ja") != "変更を破棄" {
		t.Errorf("button = %+v", b)
	}
	if b := (Action{Run: [][]string{{"git", "commit", "-m", "x"}}}); !b.Commits() {
		t.Error("git commit does not commit")
	}
	typ := c.Files[1].Fields[1].Items[2]
	want := []Option{
		{Value: "休業", Label: Text{"en": "Closed"}},
		{Value: "時間変更", Label: Text{"en": "Changed hours"}},
	}
	if !reflect.DeepEqual(typ.Options, want) {
		t.Errorf("options = %+v, want %+v", typ.Options, want)
	}
}

func TestParseDefaults(t *testing.T) {
	c, err := Parse([]byte(`
[[file]]
path = "a.toml"
  [[file.field]]
  key = "e"
  type = "enum"
  options = ["x", "y"]
`))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Actions) != 0 {
		t.Errorf("buttons = %+v", c.Actions)
	}
	if c.Repository.Branch != "main" {
		t.Errorf("branch = %q", c.Repository.Branch)
	}
	if got := c.Files[0].Fields[0].Options; !reflect.DeepEqual(got, []Option{{Value: "x"}, {Value: "y"}}) {
		t.Errorf("options = %+v", got)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, src, want string
	}{
		{"no file", `[repository]`, "no [[file]]"},
		{"action without type", "[[action]]\nlabel = { en = \"x\" }\nrun = [[\"git\"]]\n", "action[0]: type must be button"},
		{"button without label", "[[action]]\ntype = \"button\"\nrun = [[\"git\"]]\n", "action[0]: label is empty"},
		{"button without run", "[[action]]\ntype = \"button\"\nlabel = { en = \"x\" }\n", "action[0]: run is empty"},
		{"button with an empty command", "[[action]]\ntype = \"button\"\nlabel = { en = \"x\" }\nrun = [[]]\n", "action[0]: a command is empty"},
		{"button style", "[[action]]\ntype = \"button\"\nlabel = { en = \"x\" }\nrun = [[\"git\"]]\nstyle = \"red\"\n", "style must be"},
		{"button when", "[[action]]\ntype = \"button\"\nlabel = { en = \"x\" }\nrun = [[\"git\"]]\nwhen = \"never\"\n", "when must be"},
		{"typo", "[[file]]\npath = \"a.toml\"\nlable = 1\n", "lable"},
		{"outside", "[[file]]\npath = \"../a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n", "inside the repository"},
		{"twice", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n", "appears twice"},
		{"unknown type", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"strng\"\n", `unknown type "strng"`},
		{"duplicate key", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n", "a.toml: k: key appears twice"},
		{"enum without options", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"enum\"\n", "enum needs options"},
		{"options on string", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\noptions = [\"a\"]\n", "options are only for enum"},
		{"bad option", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"enum\"\noptions = [{ valu = \"a\" }]\n", `unknown key "valu"`},
		{"table without items", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"table\"\n", "table needs items"},
		{"items on string", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"string\"\n[[file.field.item]]\nkey = \"x\"\ntype = \"string\"\n", "items are only for"},
		{"nested error", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"table\"\n[[file.field.item]]\nkey = \"x\"\ntype = \"nope\"\n", "a.toml: k: x: unknown type"},
		{"sort key", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"table_array\"\nsort = { key = \"y\" }\n[[file.field.item]]\nkey = \"x\"\ntype = \"string\"\n", `sort key "y"`},
		{"sort order", "[[file]]\npath = \"a.toml\"\n[[file.field]]\nkey = \"k\"\ntype = \"table_array\"\nsort = { key = \"x\", order = \"up\" }\n[[file.field.item]]\nkey = \"x\"\ntype = \"string\"\n", "asc or desc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.src))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want one containing %q", err, tt.want)
			}
		})
	}
}

func TestTextGet(t *testing.T) {
	tests := []struct {
		text Text
		lang string
		want string
	}{
		{Text{"ja": "日", "en": "E"}, "ja", "日"},
		{Text{"ja": "日", "en": "E"}, "ja-JP", "日"},
		{Text{"ja": "日", "en": "E"}, "fr", "E"},
		{Text{"pt-BR": "B", "pt": "P"}, "pt-BR", "B"},
		{Text{"ja": "日", "de": "D"}, "fr", "D"},
		{nil, "ja", ""},
	}
	if s, ok := (Text{"en": "E", "pt": "P"}).Lookup("pt-BR"); s != "P" || !ok {
		t.Errorf("Lookup = %q, %v", s, ok)
	}
	if _, ok := (Text{"en": "E"}).Lookup("ja"); ok {
		t.Error("Lookup fell back to English")
	}
	for _, tt := range tests {
		if got := tt.text.Get(tt.lang); got != tt.want {
			t.Errorf("%v.Get(%q) = %q, want %q", tt.text, tt.lang, got, tt.want)
		}
	}
}

func TestCheckAndDecodeJSON(t *testing.T) {
	c, err := Load("../../examples/site")
	if err != nil {
		t.Fatal(err)
	}
	hours := c.Files[1].Fields
	vs, ps, err := DecodeJSON(hours, []byte(`{
		"notes": ["a", null],
		"closed": [
			{"date": "2027-02-30", "type": "休業"},
			{"date": "2027-01-01", "type": "閉店", "end": null, "extra": 1},
			{"type": "時間変更"}
		],
		"unknown": true
	}`))
	if err != nil {
		t.Fatal(err)
	}
	ps = append(ps, Check(hours, vs)...)
	var got []string
	for _, p := range ps {
		got = append(got, p.Path+" "+p.Code)
	}
	want := []string{
		"closed[0].date invalid_date",
		"notes wrong_type",
		"closed[0].date required",
		"closed[1].type not_an_option",
		"closed[1].extra unknown_field",
		"closed[2].date required",
		"unknown unknown_field",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	vs, ps, err = DecodeJSON(hours, []byte(`{"notes": [], "closed": [{"date": "2027-01-01", "type": "休業", "note": ""}]}`))
	if err != nil || len(ps) > 0 {
		t.Fatal(err, ps)
	}
	if ps := Check(hours, vs); len(ps) > 0 {
		t.Fatal(ps)
	}
	want2 := Values{
		"notes":  []string{},
		"closed": []Values{{"date": toml.LocalDate{Year: 2027, Month: 1, Day: 1}, "type": "休業", "note": ""}},
	}
	if !reflect.DeepEqual(vs, want2) {
		t.Errorf("values = %#v", vs)
	}

	for _, in := range []string{`{"notes": []} x`, `{"notes": []} {}`} {
		if _, _, err := DecodeJSON(hours, []byte(in)); err == nil {
			t.Errorf("no error for %s", in)
		}
	}
}
