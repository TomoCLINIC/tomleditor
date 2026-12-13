package ui

import (
	"testing"

	"github.com/TomoCLINIC/tomleditor/internal/app"
)

func TestPathKey(t *testing.T) {
	if pathKey(app.Path{"a.b"}) == pathKey(app.Path{"a", "b"}) {
		t.Error(`"a.b" and "a", "b" have the same key`)
	}
	if pathKey(app.Path{"a", 0}) == pathKey(app.Path{"a", "0"}) {
		t.Error("an index and a key have the same key")
	}
}
