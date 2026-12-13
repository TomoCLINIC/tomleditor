package ui

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func lastDirFile() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "tomleditor", "last-dir"), nil
}

// loadLastDir returns the repository opened last time, or "".
func loadLastDir() string {
	name, err := lastDirFile()
	if err != nil {
		return ""
	}
	b, err := os.ReadFile(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func saveLastDir(dir string) {
	name, err := lastDirFile()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return
	}
	_ = os.WriteFile(name, []byte(dir+"\n"), 0o644)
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
