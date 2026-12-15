package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/TomoCLINIC/tomleditor/internal/git"
)

// The functions in this file only run git in a directory. They do not touch
// an Editor, so a user interface can run them in the background; it should
// call Editor.Reload once they return.

// Status is the state of the working tree, without asking origin.
type Status struct {
	Branch string
	// Changed are the files of the configuration with changes not
	// committed yet.
	Changed []string
	// Ahead is the number of commits not pushed yet, compared with the
	// last fetched origin.
	Ahead int
	// NoIdentity means that user.name or user.email is not set, so
	// committing would fail.
	NoIdentity bool
	// Committed is the content of each file of the configuration in the
	// last commit, nil when it is not there.
	Committed map[string][]byte
	Err       error
}

// GetStatus returns the status of the working tree in dir. paths are the
// files of the configuration.
func GetStatus(ctx context.Context, dir, branch string, paths []string) Status {
	r := &git.Repo{Dir: dir}
	var s Status
	if s.Branch, s.Err = r.Branch(ctx); s.Err != nil {
		return s
	}
	name, email := r.Identity(ctx)
	s.NoIdentity = name == "" || email == ""
	changed, err := r.Changed(ctx)
	if err != nil {
		s.Err = err
		return s
	}
	s.Changed, _ = split(changed, paths)
	s.Committed = map[string][]byte{}
	for _, p := range paths {
		if slices.Contains(s.Changed, p) {
			if b, err := r.Committed(ctx, p); err == nil {
				s.Committed[p] = []byte(b)
			} else {
				s.Committed[p] = nil
			}
		} else if b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p))); err == nil {
			// Not changed: the file is the same as in the commit.
			s.Committed[p] = b
		}
	}
	// Without origin/<branch> (never fetched), there is nothing to compare.
	s.Ahead, _, _ = r.AheadBehind(ctx, branch)
	return s
}

// split separates the changed paths that are files of the configuration
// from the others.
func split(changed, paths []string) (managed, others []string) {
	for _, c := range changed {
		if slices.Contains(paths, c) {
			managed = append(managed, c)
		} else {
			others = append(others, c)
		}
	}
	return managed, others
}

// SyncResult is what Sync did.
type SyncResult struct {
	// WrongBranch is the current branch when it is not the configured one.
	// Nothing else is done then.
	WrongBranch string
	// FetchErr is why fetching from origin failed (offline, authentication).
	FetchErr error
	// Dirty are the files of the configuration with changes not committed
	// yet. Sync does not take the commits of origin then.
	Dirty []string
	// Others are the other changed files. They are left alone.
	Others []string
	// Pulled is the number of commits taken from origin.
	Pulled int
	// Ahead is the number of commits not pushed yet.
	Ahead int
	// Conflict means that the local commits conflict with those of origin.
	// The working tree is left as it was.
	Conflict bool
	Err      error
}

// wrongBranch returns the current branch when it is not branch.
func wrongBranch(ctx context.Context, r *git.Repo, branch string) (string, error) {
	cur, err := r.Branch(ctx)
	switch {
	case err != nil:
		return "", err
	case cur == "":
		return "(detached HEAD)", nil
	case cur != branch:
		return cur, nil
	}
	return "", nil
}

// Sync brings the working tree up to date with origin: it fast-forwards
// when there are no local commits, and rebases them otherwise.
func Sync(ctx context.Context, dir, branch string, paths []string) SyncResult {
	r := &git.Repo{Dir: dir}
	var res SyncResult
	if res.WrongBranch, res.Err = wrongBranch(ctx, r, branch); res.WrongBranch != "" || res.Err != nil {
		return res
	}
	if err := r.Fetch(ctx, branch); err != nil {
		res.FetchErr = err
		return res
	}
	changed, err := r.Changed(ctx)
	if err != nil {
		res.Err = err
		return res
	}
	res.Dirty, res.Others = split(changed, paths)
	ahead, behind, err := r.AheadBehind(ctx, branch)
	if err != nil {
		res.Err = err
		return res
	}
	res.Ahead = ahead
	if len(res.Dirty) > 0 || behind == 0 {
		return res
	}
	if ahead == 0 {
		err = r.FastForward(ctx, branch)
	} else {
		err = r.Rebase(ctx, branch)
	}
	switch {
	case errors.Is(err, git.ErrConflict):
		res.Conflict = true
	case err != nil:
		res.Err = err
	default:
		res.Pulled = behind
	}
	return res
}

// Save commits the changed files of the configuration. It returns false
// when there is nothing to commit.
func Save(ctx context.Context, dir string, paths []string) (bool, error) {
	r := &git.Repo{Dir: dir}
	changed, err := r.Changed(ctx)
	if err != nil {
		return false, err
	}
	managed, _ := split(changed, paths)
	if len(managed) == 0 {
		return false, nil
	}
	return r.Commit(ctx, "Update "+strings.Join(managed, ", "), managed...)
}

// PublishResult is what Publish did.
type PublishResult struct {
	// WrongBranch is the current branch when it is not the configured one.
	// Nothing is pushed then.
	WrongBranch string
	// Pushed is the number of commits pushed.
	Pushed int
	// Conflict means that the local commits conflict with those of origin.
	// Nothing was pushed, and the working tree is left as it was.
	Conflict bool
	Err      error
}

// Publish pushes the local commits, rebasing them first on the commits of
// origin if needed.
func Publish(ctx context.Context, dir, branch string) PublishResult {
	r := &git.Repo{Dir: dir}
	var res PublishResult
	if res.WrongBranch, res.Err = wrongBranch(ctx, r, branch); res.WrongBranch != "" || res.Err != nil {
		return res
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := r.Fetch(ctx, branch); err != nil {
			res.Err = err
			return res
		}
		ahead, behind, err := r.AheadBehind(ctx, branch)
		if err != nil {
			res.Err = err
			return res
		}
		if ahead == 0 {
			return res
		}
		if behind > 0 {
			if err := r.Rebase(ctx, branch); err != nil {
				res.Conflict = errors.Is(err, git.ErrConflict)
				if !res.Conflict {
					res.Err = err
				}
				return res
			}
		}
		err = r.Push(ctx, branch)
		if err == nil {
			res.Pushed = ahead
			return res
		}
		if !git.IsRejected(err) {
			res.Err = err
			return res
		}
		// Someone pushed between our fetch and push: try once more.
	}
	res.Err = errors.New("origin keeps changing; try again later")
	return res
}

// Discard throws away the changes of the files of the configuration that
// are not committed yet.
func Discard(ctx context.Context, dir string, paths []string) error {
	r := &git.Repo{Dir: dir}
	changed, err := r.Changed(ctx)
	if err != nil {
		return err
	}
	managed, _ := split(changed, paths)
	if len(managed) == 0 {
		return nil
	}
	untracked, err := r.Untracked(ctx, managed...)
	if err != nil {
		return err
	}
	if len(untracked) > 0 {
		// Not in HEAD: discarding the changes is deleting the file.
		if err := r.Clean(ctx, untracked...); err != nil {
			return err
		}
	}
	tracked := slices.DeleteFunc(managed, func(p string) bool { return slices.Contains(untracked, p) })
	if len(tracked) == 0 {
		return nil
	}
	return r.Restore(ctx, tracked...)
}

// Diff returns the changes of the files of the configuration that are not
// committed yet.
func Diff(ctx context.Context, dir string, paths []string) (string, error) {
	return (&git.Repo{Dir: dir}).Diff(ctx, paths...)
}

// SetIdentity sets user.name and user.email of the repository.
func SetIdentity(ctx context.Context, dir, name, email string) error {
	return (&git.Repo{Dir: dir}).SetIdentity(ctx, name, email)
}
