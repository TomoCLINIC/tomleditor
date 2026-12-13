package tomledit

import (
	"reflect"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// fields parses the fields of a one-file configuration.
func fields(t *testing.T, src string) []schema.Field {
	t.Helper()
	c, err := schema.Parse([]byte("[[file]]\npath = \"a.toml\"\n" + src))
	if err != nil {
		t.Fatal(err)
	}
	return c.Files[0].Fields
}

const newsFields = `
[[file.field]]
key = "news"
type = "table_array"
  [[file.field.item]]
  key = "date"
  type = "date"
  [[file.field.item]]
  key = "title"
  type = "string"
`

func date(s string) toml.LocalDate {
	var d toml.LocalDate
	if err := d.UnmarshalText([]byte(s)); err != nil {
		panic(err)
	}
	return d
}

func news(dateTitle ...string) []schema.Values {
	l := []schema.Values{}
	for i := 0; i < len(dateTitle); i += 2 {
		l = append(l, schema.Values{"date": date(dateTitle[i]), "title": dateTitle[i+1]})
	}
	return l
}

func TestApply(t *testing.T) {
	tests := []struct {
		name   string
		fields string
		src    string
		change func(schema.Values)
		want   string
	}{
		{
			name: "string keeps comments and other keys",
			fields: `
[[file.field]]
key = "name"
type = "string"
`,
			src: `# about
name = 'A' # the name
other = 1
`,
			change: func(v schema.Values) { v["name"] = `B "b" \ c` },
			want: `# about
name = "B \"b\" \\ c" # the name
other = 1
`,
		},
		{
			name: "missing key is deleted",
			fields: `
[[file.field]]
key = "tel"
type = "string"
`,
			src:    "tel = \"1\"\nfax = \"2\"\n",
			change: func(v schema.Values) { delete(v, "tel") },
			want:   "fax = \"2\"\n",
		},
		{
			name: "multi-line text",
			fields: `
[[file.field]]
key = "body"
type = "text"
`,
			src:    "body = \"\"\n",
			change: func(v schema.Values) { v["body"] = "a\n\"b\"\t\x01" },
			want:   "body = \"\"\"\na\n\\\"b\\\"\t\\u0001\"\"\"\n",
		},
		{
			name: "integer, bool and date in a new table",
			fields: `
[[file.field]]
key = "t"
type = "table"
  [[file.field.item]]
  key = "n"
  type = "integer"
  [[file.field.item]]
  key = "b"
  type = "bool"
  [[file.field.item]]
  key = "d"
  type = "date"
`,
			src: "x = 1\n",
			change: func(v schema.Values) {
				v["t"] = schema.Values{"n": int64(-3), "b": true, "d": date("2027-01-02")}
			},
			want: "x = 1\n\n[t]\nn = -3\nb = true\nd = 2027-01-02\n",
		},
		{
			name: "string list is written one element per line",
			fields: `
[[file.field]]
key = "l"
type = "string_list"
[[file.field]]
key = "n"
type = "integer_list"
`,
			src:    "l = [\"a\"]\nn = [1,2]\n",
			change: func(v schema.Values) { v["l"] = []string{"a", "b"}; v["n"] = []int64{1, 3} },
			want:   "l = [\n  \"a\",\n  \"b\",\n]\nn = [1, 3]\n",
		},
		{
			name:   "removing the first element keeps the comment above it",
			fields: newsFields,
			src: `# How to write news
[[news]]
date = 2026-01-01
title = "a"

[[news]]
date = 2026-01-02
title = "b" # kept
`,
			change: func(v schema.Values) { v["news"] = news("2026-01-02", "b") },
			want: `# How to write news
[[news]]
date = 2026-01-02
title = "b" # kept
`,
		},
		{
			name:   "removing an element in the middle and appending one",
			fields: newsFields,
			src: `[[news]]
date = 2026-01-01
title = "a"

[[news]]
date = 2026-01-02
title = "b"

[[news]]
date = 2026-01-03
title = "c"
`,
			change: func(v schema.Values) {
				v["news"] = news("2026-01-01", "a", "2026-01-03", "c", "2026-01-04", "d")
			},
			want: `[[news]]
date = 2026-01-01
title = "a"

[[news]]
date = 2026-01-03
title = "c"

[[news]]
date = 2026-01-04
title = "d"
`,
		},
		{
			name:   "replacing every element updates the first one in place",
			fields: newsFields,
			src: `# How to write news
[[news]]
date = 2026-01-01
title = "a"

# footer
x = 1
`,
			change: func(v schema.Values) { v["news"] = news("2026-02-01", "z") },
			want: `# How to write news
[[news]]
date = 2026-02-01
title = "z"

# footer
x = 1
`,
		},
		{
			name:   "creating an array of tables",
			fields: newsFields,
			src:    "x = 1\n",
			change: func(v schema.Values) { v["news"] = news("2026-01-01", "a", "2026-01-02", "b") },
			want:   "x = 1\n\n[[news]]\ndate = 2026-01-01\ntitle = \"a\"\n\n[[news]]\ndate = 2026-01-02\ntitle = \"b\"\n",
		},
		{
			name:   "editing an element keeps it in place",
			fields: newsFields,
			src: `# A
[[news]]
date = 2026-01-01
title = "a"
extra = 1

# B
[[news]]
date = 2026-01-02
title = "b"
extra = 2
`,
			change: func(v schema.Values) { v["news"].([]schema.Values)[0]["title"] = "a2" },
			want: `# A
[[news]]
date = 2026-01-01
title = "a2"
extra = 1

# B
[[news]]
date = 2026-01-02
title = "b"
extra = 2
`,
		},
		{
			name:   "editing one element and removing another",
			fields: newsFields,
			src: `[[news]]
date = 2026-01-01
title = "a"

[[news]]
date = 2026-01-02
title = "b"
extra = 2

[[news]]
date = 2026-01-03
title = "c"
`,
			change: func(v schema.Values) {
				l := v["news"].([]schema.Values)
				l[1]["title"] = "b2"
				v["news"] = l[1:]
			},
			want: `[[news]]
date = 2026-01-02
title = "b2"
extra = 2

[[news]]
date = 2026-01-03
title = "c"
`,
		},
		{
			name:   "CRLF",
			fields: newsFields,
			src:    "[[news]]\r\ndate = 2026-01-01\r\ntitle = \"a\"\r\n",
			change: func(v schema.Values) { v["news"] = news("2026-01-01", "a\nb") },
			want:   "[[news]]\r\ndate = 2026-01-01\r\ntitle = \"a\\nb\"\r\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := fields(t, tt.fields)
			d, err := Parse([]byte(tt.src))
			if err != nil {
				t.Fatal(err)
			}
			v, err := d.Read(fs)
			if err != nil {
				t.Fatal(err)
			}
			// Writing the values read changes nothing.
			if err := d.Apply(fs, v); err != nil {
				t.Fatal(err)
			}
			if got := string(d.Bytes()); got != tt.src {
				t.Fatalf("applying unchanged values:\n%s", got)
			}

			tt.change(v)
			if err := d.Apply(fs, v); err != nil {
				t.Fatal(err)
			}
			if got := string(d.Bytes()); got != tt.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, tt.want)
			}
			// What was written reads back as the same values.
			back, err := d.Read(fs)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(back, v) {
				t.Errorf("read back %#v, want %#v", back, v)
			}
		})
	}
}

func TestReadWrongType(t *testing.T) {
	fs := fields(t, `
[[file.field]]
key = "d"
type = "date"
[[file.field]]
key = "t"
type = "table"
  [[file.field.item]]
  key = "n"
  type = "integer"
`)
	d, err := Parse([]byte("d = \"2026-01-01\"\n[t]\nn = 1.5\n"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = d.Read(fs)
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"d: must be a local date", "t.n: must be an integer"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

func TestApplyToEmptyArray(t *testing.T) {
	fs := fields(t, newsFields)
	d, err := Parse([]byte("news = []\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Apply(fs, schema.Values{"news": news("2026-01-01", "a")}); err == nil {
		t.Error("no error")
	}
}

func TestApplyInsertAtStart(t *testing.T) {
	fs := fields(t, newsFields)
	src := `# A
[[news]]
date = 2026-01-01
title = "a"
extra = 1

# B
[[news]]
date = 2026-01-02
title = "b"
extra = 2
`
	d, err := Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	v, err := d.Read(fs)
	if err != nil {
		t.Fatal(err)
	}
	l := v["news"].([]schema.Values)
	l[0]["title"] = "a2"
	v["news"] = append(news("2026-01-03", "x"), l...)
	if err := d.Apply(fs, v); err != nil {
		t.Fatal(err)
	}
	// The new element goes to the end: the edit package cannot insert.
	want := src[:strings.Index(src, `"a"`)] + `"a2"` + src[strings.Index(src, `"a"`)+3:] +
		"\n[[news]]\ndate = 2026-01-03\ntitle = \"x\"\n"
	if got := string(d.Bytes()); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}
