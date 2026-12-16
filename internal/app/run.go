package app

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/TomoCLINIC/tomleditor/internal/git"
)

// RunResult is what Run did.
type RunResult struct {
	// WrongBranch is the current branch when it is not the configured one.
	// Nothing is run then.
	WrongBranch string
	// Output is what the commands wrote to stdout and stderr.
	Output string
	Err    error
}

// Run runs the commands of a button one by one in dir, without a shell. It
// stops at the first one that fails, and then runs all of onError, whose
// own failures are ignored.
func Run(ctx context.Context, dir, branch string, commands, onError [][]string) RunResult {
	var res RunResult
	if res.WrongBranch, res.Err = wrongBranch(ctx, &git.Repo{Dir: dir}, branch); res.WrongBranch != "" || res.Err != nil {
		return res
	}
	var all strings.Builder
	for _, args := range commands {
		out, err := runCommand(ctx, dir, args)
		all.WriteString(out)
		if err == nil {
			continue
		}
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		res.Err = fmt.Errorf("%s: %s", strings.Join(args, " "), msg)
		// ctx may be what stopped the command: clean up anyway.
		ectx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
		defer cancel()
		for _, args := range onError {
			_, _ = runCommand(ectx, dir, args)
		}
		break
	}
	res.Output = all.String()
	return res
}

func runCommand(ctx context.Context, dir string, args []string) (string, error) {
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = dir
	// Nobody sees a terminal to type a password in.
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0")
	// Do not wait forever for processes left behind by a killed command.
	cmd.WaitDelay = 5 * time.Second
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}
