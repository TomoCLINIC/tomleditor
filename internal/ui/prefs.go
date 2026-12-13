package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// configDir returns the directory of the files of tomleditor:
// $XDG_CONFIG_HOME/tomleditor, or ~/.config/tomleditor, also on macOS where
// os.UserConfigDir is ~/Library/Application Support. On Windows, it is
// %AppData%\tomleditor.
func configDir() (string, error) {
	if runtime.GOOS == "windows" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(dir, "tomleditor"), nil
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(dir) {
		return filepath.Join(dir, "tomleditor"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "tomleditor"), nil
}

// prefs is what tomleditor remembers between runs, in state.toml of
// configDir.
type prefs struct {
	// LastDir is the repository opened last time.
	LastDir string `toml:"last_dir"`
}

func prefsFile() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "state.toml"), nil
}

func loadPrefs() prefs {
	var p prefs
	name, err := prefsFile()
	if err != nil {
		return p
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return p
	}
	// A broken file is the same as none: it is only a convenience.
	_ = toml.Unmarshal(b, &p)
	return p
}

func savePrefs(p prefs) error {
	name, err := prefsFile()
	if err != nil {
		return err
	}
	b, err := toml.Marshal(p)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}

// loadLastDir returns the repository opened last time, or "".
func loadLastDir() string {
	return loadPrefs().LastDir
}

func saveLastDir(dir string) {
	p := loadPrefs()
	if p.LastDir == dir {
		return
	}
	p.LastDir = dir
	_ = savePrefs(p)
}

// errNoChooser means that this system has no folder chooser tomleditor
// knows how to show.
var errNoChooser = errors.New("no folder chooser")

// chooseFolder shows the folder chooser of the system. It returns "" when
// the user cancels.
func chooseFolder(ctx context.Context, prompt string) (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "osascript",
			"-e", `on run argv`,
			"-e", `POSIX path of (choose folder with prompt (item 1 of argv))`,
			"-e", `end run`, prompt)
	case "windows":
		script := `Add-Type -AssemblyName System.Windows.Forms; ` +
			`$d = New-Object System.Windows.Forms.FolderBrowserDialog; ` +
			`$d.Description = $env:TOMLEDITOR_PROMPT; ` +
			`if ($d.ShowDialog() -eq 'OK') { [Console]::OutputEncoding = [Text.Encoding]::UTF8; $d.SelectedPath }`
		cmd = exec.CommandContext(ctx, "powershell", "-NoProfile", "-STA", "-Command", script)
		cmd.Env = append(os.Environ(), "TOMLEDITOR_PROMPT="+prompt)
	default:
		if _, err := exec.LookPath("zenity"); err != nil {
			return "", errNoChooser
		}
		cmd = exec.CommandContext(ctx, "zenity", "--file-selection", "--directory", "--title", prompt)
	}
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", nil // canceled
		}
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
