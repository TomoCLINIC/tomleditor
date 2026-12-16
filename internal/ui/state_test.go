package ui

import (
	"errors"
	"testing"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/schema"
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

func TestOpenChosen(t *testing.T) {
	s := newState()
	s.dir = "/site"
	s.startOpening()
	first := s.openings
	s.cancelOpening()
	s.openChosen(first, "/does/not/exist", nil)
	if s.openErr != "" {
		t.Error("the result of a chooser is used after canceling")
	}
	// Shown again: the chooser of the first time still does not count.
	s.startOpening()
	s.openChosen(first, "/does/not/exist", nil)
	s.openChosen(first, "", errors.New("failed"))
	if s.openErr != "" || s.dir != "/site" {
		t.Error("the result of a canceled chooser is used after opening again")
	}
	s.openChosen(s.openings, "/does/not/exist", nil)
	if s.openErr == "" {
		t.Error("the result of the current chooser is ignored")
	}
}

func TestCanPress(t *testing.T) {
	always, changed, unpublished := schema.Action{}, schema.Action{When: "changed"}, schema.Action{When: "unpublished"}
	discard := schema.Action{When: "changed", DiscardInputs: true}
	for _, tt := range []struct {
		name   string
		status app.Status
		draft  bool
		want   [4]bool // always, changed, unpublished, discard
	}{
		{"clean", app.Status{}, false, [4]bool{true, false, false, false}},
		{"changed", app.Status{Changed: []string{"a"}, Ahead: 1}, false, [4]bool{true, true, false, true}},
		{"unpublished", app.Status{Ahead: 1}, false, [4]bool{true, false, true, false}},
		{"problem", app.Status{Ahead: 1}, true, [4]bool{false, false, false, true}},
	} {
		s := newState()
		s.editor, s.status = &app.Editor{}, tt.status
		if tt.draft {
			s.drafts = map[string]draft{"x": {}}
		}
		got := [4]bool{s.canPress(&always), s.canPress(&changed), s.canPress(&unpublished), s.canPress(&discard)}
		if got != tt.want {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
