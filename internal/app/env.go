package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// SetupPath adds the usual directories of Homebrew to PATH on macOS: an
// application started from the Finder does not get the PATH of the shell,
// so commands like gh would not be found.
func SetupPath() {
	if runtime.GOOS == "darwin" {
		os.Setenv("PATH", addPath(os.Getenv("PATH"), "/opt/homebrew/bin", "/usr/local/bin"))
	}
}

// addPath appends the directories that are not in path yet.
func addPath(path string, dirs ...string) string {
	list := filepath.SplitList(path)
	for _, d := range dirs {
		if !slices.Contains(list, d) {
			list = append(list, d)
		}
	}
	return strings.Join(list, string(os.PathListSeparator))
}
