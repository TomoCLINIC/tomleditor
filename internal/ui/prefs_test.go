package ui

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLastDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses %AppData%")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	if got := loadLastDir(); got != "" {
		t.Errorf("loadLastDir = %q before saving", got)
	}
	saveLastDir("/a/b")
	if got := loadLastDir(); got != "/a/b" {
		t.Errorf("loadLastDir = %q", got)
	}
	b, err := os.ReadFile(filepath.Join(home, ".config", "tomleditor", "state.toml"))
	if err != nil || string(b) != "last_dir = '/a/b'\n" {
		t.Errorf("state.toml = %q, %v", b, err)
	}

	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	saveLastDir("/c")
	if _, err := os.Stat(filepath.Join(xdg, "tomleditor", "state.toml")); err != nil {
		t.Error(err)
	}
}
