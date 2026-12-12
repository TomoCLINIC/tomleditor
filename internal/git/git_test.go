package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setup makes a bare origin with one commit on main, and two clones.
func setup(t *testing.T) (a, b *Repo) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitCmd(t, root, "init", "-q", "--bare", "-b", "main", origin)
	dirs := []string{filepath.Join(root, "a"), filepath.Join(root, "b")}
	gitCmd(t, root, "clone", "-q", origin, dirs[0])
	gitCmd(t, dirs[0], "config", "user.name", "A")
	gitCmd(t, dirs[0], "config", "user.email", "a@example.com")
	gitCmd(t, dirs[0], "switch", "-q", "-c", "main")
	write(t, dirs[0], "data.toml", "a = 1\n\n# x\n\nb = 1\n")
	gitCmd(t, dirs[0], "add", ".")
	gitCmd(t, dirs[0], "commit", "-q", "-m", "first")
	gitCmd(t, dirs[0], "push", "-q", "origin", "main")
	gitCmd(t, root, "clone", "-q", origin, dirs[1])
	gitCmd(t, dirs[1], "config", "user.name", "B")
	gitCmd(t, dirs[1], "config", "user.email", "b@example.com")
	return &Repo{Dir: dirs[0]}, &Repo{Dir: dirs[1]}
}

func TestWorkflow(t *testing.T) {
	ctx := context.Background()
	a, b := setup(t)

	if br, err := a.Branch(ctx); err != nil || br != "main" {
		t.Fatalf("Branch = %q, %v", br, err)
	}
	if name, email := a.Identity(ctx); name != "A" || email != "a@example.com" {
		t.Errorf("Identity = %q, %q", name, email)
	}

	// A edits and commits only data.toml.
	write(t, a.Dir, "data.toml", "a = 2\n\n# x\n\nb = 1\n")
	write(t, a.Dir, "other.txt", "x")
	changed, err := a.Changed(ctx)
	if err != nil || !reflect.DeepEqual(changed, []string{"data.toml", "other.txt"}) {
		t.Fatalf("Changed = %q, %v", changed, err)
	}
	if diff, err := a.Diff(ctx, "data.toml"); err != nil || diff == "" {
		t.Fatalf("Diff = %q, %v", diff, err)
	}
	if ok, err := a.Commit(ctx, "Update a", "data.toml"); !ok || err != nil {
		t.Fatalf("Commit = %v, %v", ok, err)
	}
	if ok, err := a.Commit(ctx, "Nothing", "data.toml"); ok || err != nil {
		t.Fatalf("Commit without change = %v, %v", ok, err)
	}
	if changed, _ := a.Changed(ctx); !reflect.DeepEqual(changed, []string{"other.txt"}) {
		t.Errorf("Changed after commit = %q", changed)
	}
	if err := a.Fetch(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if ahead, behind, err := a.AheadBehind(ctx, "main"); ahead != 1 || behind != 0 || err != nil {
		t.Fatalf("AheadBehind = %d, %d, %v", ahead, behind, err)
	}
	if log, err := a.Log(ctx, "main"); err != nil || !reflect.DeepEqual(log, []string{"Update a"}) {
		t.Fatalf("Log = %q, %v", log, err)
	}
	if err := a.Push(ctx, "main"); err != nil {
		t.Fatal(err)
	}

	// B is behind and fast-forwards.
	if err := b.Fetch(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if ahead, behind, _ := b.AheadBehind(ctx, "main"); ahead != 0 || behind != 1 {
		t.Fatalf("B AheadBehind = %d, %d", ahead, behind)
	}
	if err := b.FastForward(ctx, "main"); err != nil {
		t.Fatal(err)
	}

	// Both commit different lines: B's push is rejected, then a rebase
	// succeeds.
	write(t, a.Dir, "data.toml", "a = 3\n\n# x\n\nb = 1\n")
	a.Commit(ctx, "a = 3", "data.toml")
	if err := a.Push(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	write(t, b.Dir, "data.toml", "a = 2\n\n# x\n\nb = 2\n")
	b.Commit(ctx, "b = 2", "data.toml")
	if err := b.Push(ctx, "main"); !IsRejected(err) {
		t.Fatalf("Push = %v, want rejected", err)
	}
	b.Fetch(ctx, "main")
	if err := b.Rebase(ctx, "main"); err != nil {
		t.Fatal(err)
	}
	if err := b.Push(ctx, "main"); err != nil {
		t.Fatal(err)
	}

	// Both change the same line: the rebase is aborted.
	a.Fetch(ctx, "main")
	a.FastForward(ctx, "main")
	write(t, a.Dir, "data.toml", "a = 4\n\n# x\n\nb = 2\n")
	a.Commit(ctx, "a = 4", "data.toml")
	a.Push(ctx, "main")
	write(t, b.Dir, "data.toml", "a = 5\n\n# x\n\nb = 2\n")
	b.Commit(ctx, "a = 5", "data.toml")
	b.Fetch(ctx, "main")
	if err := b.Rebase(ctx, "main"); !errors.Is(err, ErrConflict) {
		t.Fatalf("Rebase = %v, want ErrConflict", err)
	}
	if got, _ := os.ReadFile(filepath.Join(b.Dir, "data.toml")); string(got) != "a = 5\n\n# x\n\nb = 2\n" {
		t.Errorf("after abort: %q", got)
	}

	// Restore discards uncommitted changes.
	write(t, b.Dir, "data.toml", "broken")
	if err := b.Restore(ctx, "data.toml"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(b.Dir, "data.toml")); string(got) != "a = 5\n\n# x\n\nb = 2\n" {
		t.Errorf("after restore: %q", got)
	}
}

func TestDetachedAndMissingIdentity(t *testing.T) {
	ctx := context.Background()
	a, _ := setup(t)
	gitCmd(t, a.Dir, "config", "--unset", "user.name")
	if name, _ := a.Identity(ctx); name != "" {
		t.Errorf("name = %q", name)
	}
	if err := a.SetIdentity(ctx, "N", "n@example.com"); err != nil {
		t.Fatal(err)
	}
	if name, email := a.Identity(ctx); name != "N" || email != "n@example.com" {
		t.Errorf("Identity = %q, %q", name, email)
	}
	gitCmd(t, a.Dir, "switch", "-q", "--detach")
	if br, err := a.Branch(ctx); br != "" || err != nil {
		t.Errorf("Branch = %q, %v", br, err)
	}
}
