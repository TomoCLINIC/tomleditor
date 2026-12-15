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

func TestCancelOpening(t *testing.T) {
	s := newState()
	if !s.showOpener() {
		t.Error("no opener without a repository")
	}
	e := &app.Editor{}
	s.dir, s.editor, s.selected = "/site", e, 2
	s.startOpening()
	if !s.showOpener() {
		t.Error("no opener after startOpening")
	}
	s.open("/does/not/exist")
	if !s.showOpener() || s.openErr == "" {
		t.Error("a folder that does not exist closed the opener")
	}
	s.cancelOpening()
	if s.showOpener() || s.openErr != "" || s.dir != "/site" || s.editor != e || s.selected != 2 {
		t.Errorf("state after canceling = %+v", s)
	}
}
