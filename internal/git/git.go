// Package git runs the git command in a repository. Authentication is left
// to git itself (credential helpers, SSH keys, gh auth setup-git).
package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Repo is a working tree.
type Repo struct {
	Dir string
}

// Error is a failed git command.
type Error struct {
	Args   []string
	Stderr string
	Err    error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return "git " + strings.Join(e.Args, " ") + ": " + msg
}

func (e *Error) Unwrap() error { return e.Err }

// ErrNotFound means that the git command is not installed.
var ErrNotFound = errors.New("git command not found")

func (r *Repo) run(ctx context.Context, args ...string) (string, error) {
	if _, err := exec.LookPath("git"); err != nil {
		return "", ErrNotFound
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = r.Dir
	// Never wait for a password on a terminal nobody sees; a credential
	// helper or SSH agent must answer instead.
	cmd.Env = append(cmd.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), &Error{Args: args, Stderr: stderr.String(), Err: err}
	}
	return stdout.String(), nil
}

// Root returns the top directory of the working tree containing Dir.
func (r *Repo) Root(ctx context.Context) (string, error) {
	out, err := r.run(ctx, "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// Branch returns the current branch, or "" on a detached HEAD.
func (r *Repo) Branch(ctx context.Context) (string, error) {
	out, err := r.run(ctx, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil {
		var ge *Error
		if errors.As(err, &ge) && strings.TrimSpace(ge.Stderr) == "" {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// Identity returns user.name and user.email, empty when not set.
func (r *Repo) Identity(ctx context.Context) (name, email string) {
	name, _ = r.run(ctx, "config", "user.name")
	email, _ = r.run(ctx, "config", "user.email")
	return strings.TrimSpace(name), strings.TrimSpace(email)
}

// SetIdentity sets user.name and user.email for this repository.
func (r *Repo) SetIdentity(ctx context.Context, name, email string) error {
	if _, err := r.run(ctx, "config", "user.name", name); err != nil {
		return err
	}
	_, err := r.run(ctx, "config", "user.email", email)
	return err
}

// Changed returns the paths, relative to the root of the working tree and
// separated by "/", that differ from HEAD or are untracked.
func (r *Repo) Changed(ctx context.Context) ([]string, error) {
	out, err := r.run(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return nil, err
	}
	var paths []string
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		paths = append(paths, f[3:])
		if f[0] == 'R' || f[0] == 'C' {
			i++ // the next field is the original path
		}
	}
	return paths, nil
}

// Committed returns the content of a file in HEAD, with the line endings of
// the working tree.
func (r *Repo) Committed(ctx context.Context, path string) (string, error) {
	return r.run(ctx, "cat-file", "--filters", "HEAD:"+path)
}

// Fetch fetches the branch from origin.
func (r *Repo) Fetch(ctx context.Context, branch string) error {
	_, err := r.run(ctx, "fetch", "--quiet", "origin", branch)
	return err
}

// AheadBehind counts the commits only in HEAD (ahead) and only in
// origin/<branch> (behind).
func (r *Repo) AheadBehind(ctx context.Context, branch string) (ahead, behind int, err error) {
	out, err := r.run(ctx, "rev-list", "--left-right", "--count", "HEAD...origin/"+branch)
	if err != nil {
		return 0, 0, err
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return 0, 0, fmt.Errorf("unexpected output of git rev-list: %q", out)
	}
	if ahead, err = strconv.Atoi(f[0]); err != nil {
		return 0, 0, err
	}
	if behind, err = strconv.Atoi(f[1]); err != nil {
		return 0, 0, err
	}
	return ahead, behind, nil
}

// ErrConflict means that a rebase stopped on a conflict and was aborted, so
// the working tree is as it was before.
var ErrConflict = errors.New("conflict with the commits on origin")

// FastForward merges origin/<branch> when HEAD has no commits of its own.
func (r *Repo) FastForward(ctx context.Context, branch string) error {
	_, err := r.run(ctx, "merge", "--ff-only", "--quiet", "origin/"+branch)
	return err
}

// Rebase replays the local commits on origin/<branch>, setting other
// changes aside meanwhile. On a conflict, it
// aborts the rebase and returns ErrConflict.
func (r *Repo) Rebase(ctx context.Context, branch string) error {
	_, err := r.run(ctx, "rebase", "--quiet", "--autostash", "origin/"+branch)
	if err == nil {
		return nil
	}
	// ctx may be what stopped the rebase: abort it anyway.
	actx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	if _, abortErr := r.run(actx, "rebase", "--abort"); abortErr != nil {
		return errors.Join(err, abortErr)
	}
	return fmt.Errorf("%w: %w", ErrConflict, err)
}

// Commit commits the given paths only, leaving other changes alone. It
// returns false, without error, when the paths have no change.
func (r *Repo) Commit(ctx context.Context, message string, paths ...string) (bool, error) {
	if _, err := r.run(ctx, append([]string{"add", "--"}, paths...)...); err != nil {
		return false, err
	}
	// "diff --cached --quiet" exits 1 when something is staged.
	if _, err := r.run(ctx, append([]string{"diff", "--cached", "--quiet", "--"}, paths...)...); err == nil {
		return false, nil
	}
	_, err := r.run(ctx, append([]string{"commit", "--quiet", "-m", message, "--"}, paths...)...)
	return err == nil, err
}

// Push pushes HEAD to origin/<branch>.
func (r *Repo) Push(ctx context.Context, branch string) error {
	_, err := r.run(ctx, "push", "--quiet", "origin", "HEAD:"+branch)
	return err
}

// IsRejected reports whether a push failed because origin has commits that
// HEAD does not.
func IsRejected(err error) bool {
	var ge *Error
	return errors.As(err, &ge) && (strings.Contains(ge.Stderr, "[rejected]") || strings.Contains(ge.Stderr, "non-fast-forward"))
}

// Restore discards the changes of the given paths since HEAD.
func (r *Repo) Restore(ctx context.Context, paths ...string) error {
	_, err := r.run(ctx, append([]string{"checkout", "HEAD", "--"}, paths...)...)
	return err
}

// Untracked returns those of the given paths that are untracked (and not
// ignored).
func (r *Repo) Untracked(ctx context.Context, paths ...string) ([]string, error) {
	out, err := r.run(ctx, append([]string{"ls-files", "--others", "--exclude-standard", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	var us []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			us = append(us, p)
		}
	}
	return us, nil
}

// Clean deletes the given untracked paths.
func (r *Repo) Clean(ctx context.Context, paths ...string) error {
	_, err := r.run(ctx, append([]string{"clean", "--force", "--quiet", "--"}, paths...)...)
	return err
}

// Diff returns the difference of the given paths since HEAD, including
// those that are untracked.
func (r *Repo) Diff(ctx context.Context, paths ...string) (string, error) {
	diff, err := r.run(ctx, append([]string{"diff", "HEAD", "--"}, paths...)...)
	if err != nil {
		return "", err
	}
	untracked, err := r.Untracked(ctx, paths...)
	if err != nil {
		return "", err
	}
	for _, p := range untracked {
		// "diff --no-index" exits 1 when the files differ.
		out, err := r.run(ctx, "diff", "--no-index", "--", "/dev/null", p)
		var ee *exec.ExitError
		if err != nil && !(errors.As(err, &ee) && ee.ExitCode() == 1) {
			return "", err
		}
		diff += out
	}
	return diff, nil
}

// Log returns the subjects of the commits in HEAD but not in
// origin/<branch>, newest first.
func (r *Repo) Log(ctx context.Context, branch string) ([]string, error) {
	out, err := r.run(ctx, "log", "--format=%s", "origin/"+branch+"..HEAD")
	if err != nil {
		return nil, err
	}
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, nil
	}
	return strings.Split(out, "\n"), nil
}
