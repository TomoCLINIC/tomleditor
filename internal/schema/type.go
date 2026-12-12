package schema

// Type is the kind of value a field holds, which decides both its TOML
// representation and the input the UI shows for it.
type Type string

const (
	String      Type = "string"       // TOML string, single-line input
	TextType    Type = "text"         // TOML string, multi-line input
	Integer     Type = "integer"      // TOML integer
	Bool        Type = "bool"         // TOML boolean
	Date        Type = "date"         // TOML local date (2026-12-01)
	Enum        Type = "enum"         // TOML string, one of Options
	URL         Type = "url"          // TOML string, an http(s) URL
	StringList  Type = "string_list"  // TOML array of strings
	IntegerList Type = "integer_list" // TOML array of integers
	Table       Type = "table"        // TOML table, described by Items
	TableArray  Type = "table_array"  // TOML array of tables, described by Items
)

var types = []Type{String, TextType, Integer, Bool, Date, Enum, URL, StringList, IntegerList, Table, TableArray}

func (t Type) valid() bool {
	for _, u := range types {
		if t == u {
			return true
		}
	}
	return false
}

func typeNames() []string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = string(t)
	}
	return names
}

// IsString reports whether values of the type are TOML strings.
func (t Type) IsString() bool {
	return t == String || t == TextType || t == Enum || t == URL
}

// IsList reports whether values of the type are TOML arrays of scalars.
func (t Type) IsList() bool {
	return t == StringList || t == IntegerList
}

// HasItems reports whether the field is described by Items.
func (t Type) HasItems() bool {
	return t == Table || t == TableArray
}
