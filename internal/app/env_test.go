package app

import (
	"os"
	"strings"
	"testing"
)

func TestAddPath(t *testing.T) {
	join := func(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }
	if got, want := addPath(join("/b", "/usr/bin"), "/a", "/b"), join("/b", "/usr/bin", "/a"); got != want {
		t.Errorf("addPath = %q, want %q", got, want)
	}
	if got := addPath("", "/a"); got != "/a" {
		t.Errorf("addPath of an empty path = %q", got)
	}
}
