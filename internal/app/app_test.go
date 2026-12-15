package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

func TestPath(t *testing.T) {
	vs := schema.Values{"a": schema.Values{"b": []schema.Values{{"c": "x"}}}}
	p := Path{"a", "b", 0, "c"}
	if got := p.String(); got != "a.b[0].c" {
		t.Errorf("String = %q", got)
	}
	if v, ok := Get(vs, p); !ok || v != "x" {
		t.Errorf("Get = %v, %v", v, ok)
	}
	if !Set(vs, p, "y") {
		t.Fatal("Set failed")
	}
	if v, _ := Get(vs, p); v != "y" {
		t.Errorf("after Set: %v", v)
	}
	if !Set(vs, Path{"new", "k"}, int64(1)) {
		t.Fatal("Set with a missing table failed")
	}
	if v, _ := Get(vs, Path{"new", "k"}); v != int64(1) {
		t.Errorf("new.k = %v", v)
	}
	if Set(vs, Path{"a", "b", 5, "c"}, "z") || Set(vs, Path{"missing", 0, "c"}, "z") {
		t.Error("Set out of range succeeded")
	}
	Set(vs, p, nil)
	if _, ok := Get(vs, p); ok {
		t.Error("Set nil did not delete")
	}
}

func TestNewElement(t *testing.T) {
	c, err := schema.Load("../../examples/site")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 3, 4, 10, 0, 0, 0, time.Local)
	got := NewElement(c.Files[1].Fields[1].Items, now)
	want := schema.Values{"date": toml.LocalDate{Year: 2027, Month: 3, Day: 4}, "type": "休業", "note": ""}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("NewElement = %#v", got)
	}
}

// site copies examples/site to a temporary directory.
func site(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../examples/site")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestEditor(t *testing.T) {
	dir := site(t)
	e := Open(dir)
	if e.Err != nil {
		t.Fatal(e.Err)
	}
	info := e.Files[2]
	if info.Err != nil || len(info.Problems) > 0 {
		t.Fatal(info.Err, info.Problems)
	}

	// A valid change is written at once.
	e.Set(info, Path{"tel"}, "03-0000-0000")
	if got := read(t, dir, "_data/info.toml"); !strings.Contains(got, `tel = "03-0000-0000"`) {
		t.Errorf("not written:\n%s", got)
	}
	// A change with a problem is kept in memory only.
	e.Set(info, Path{"name"}, "")
	if len(info.ProblemsAt(Path{"name"})) != 1 || !e.Unwritten() {
		t.Errorf("problems = %v", info.Problems)
	}
	if got := read(t, dir, "_data/info.toml"); !strings.Contains(got, `name = "Example Cafe"`) {
		t.Errorf("written despite a problem:\n%s", got)
	}
	e.Set(info, Path{"name"}, "New Cafe")
	if got := read(t, dir, "_data/info.toml"); !strings.Contains(got, `name = "New Cafe"`) || e.Unwritten() {
		t.Errorf("not written after fixing:\n%s", got)
	}
	if f := info.Field(Path{"access", "parking"}); f == nil || f.Type != schema.Bool {
		t.Errorf("Field = %+v", f)
	}

	// Elements of a table_array.
	hours := e.Files[1]
	i := e.AddElement(hours, Path{"closed"})
	if i != 2 {
		t.Fatalf("AddElement = %d", i)
	}
	e.Set(hours, Path{"closed", i, "note"}, "added")
	e.RemoveElement(hours, Path{"closed"}, 0)
	got := read(t, dir, "_data/hours.toml")
	if strings.Contains(got, "年末年始") || !strings.Contains(got, `note = "added"`) || !strings.Contains(got, "# 臨時休業・営業時間の変更") {
		t.Errorf("hours.toml:\n%s", got)
	}

	// Reload reads what was written.
	e.Reload()
	if v, _ := Get(e.Files[2].Values, Path{"name"}); v != "New Cafe" {
		t.Errorf("after Reload: name = %v", v)
	}
}

func TestOpenErrors(t *testing.T) {
	if e := Open(t.TempDir()); e.Err == nil || !strings.Contains(e.Err.Error(), "no _tomleditor.toml") {
		t.Errorf("Err = %v", e.Err)
	}
	dir := site(t)
	os.WriteFile(filepath.Join(dir, "_data/news.toml"), []byte("news = 1\n"), 0o644)
	e := Open(dir)
	if e.Err != nil || e.Files[0].Err == nil || e.Files[1].Err != nil {
		t.Errorf("errors: %v, %v, %v", e.Err, e.Files[0].Err, e.Files[1].Err)
	}
}

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// clones makes a bare origin holding examples/site, and two clones of it.
func clones(t *testing.T) (a, b string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "T")
	t.Setenv("GIT_AUTHOR_EMAIL", "t@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "T")
	t.Setenv("GIT_COMMITTER_EMAIL", "t@example.com")
	root := t.TempDir()
	origin := filepath.Join(root, "origin.git")
	gitCmd(t, root, "init", "-q", "--bare", "-b", "main", origin)
	a, b = filepath.Join(root, "a"), filepath.Join(root, "b")
	gitCmd(t, root, "clone", "-q", origin, a)
	if err := os.CopyFS(a, os.DirFS("../../examples/site")); err != nil {
		t.Fatal(err)
	}
	gitCmd(t, a, "switch", "-q", "-c", "main")
	gitCmd(t, a, "add", ".")
	gitCmd(t, a, "commit", "-q", "-m", "first")
	gitCmd(t, a, "push", "-q", "origin", "main")
	gitCmd(t, root, "clone", "-q", origin, b)
	for _, d := range []string{a, b} {
		gitCmd(t, d, "config", "user.name", "T")
		gitCmd(t, d, "config", "user.email", "t@example.com")
	}
	return a, b
}

func TestSaveSyncPublish(t *testing.T) {
	ctx := context.Background()
	a, b := clones(t)
	ea, eb := Open(a), Open(b)
	paths := ea.Paths()

	// A edits, saves and publishes.
	ea.Set(ea.Files[2], Path{"tel"}, "03-1111-1111")
	if s := GetStatus(ctx, a, "main", paths); !reflect.DeepEqual(s.Changed, []string{"_data/info.toml"}) || s.Err != nil || s.NoIdentity {
		t.Fatalf("status = %+v", s)
	}
	if diff, err := Diff(ctx, a, paths); err != nil || !strings.Contains(diff, "+tel = \"03-1111-1111\"") {
		t.Fatalf("Diff = %q, %v", diff, err)
	}
	if ok, err := Save(ctx, a, paths); !ok || err != nil {
		t.Fatalf("Save = %v, %v", ok, err)
	}
	if msg := gitCmd(t, a, "log", "-1", "--format=%s"); msg != "Update _data/info.toml\n" {
		t.Errorf("message = %q", msg)
	}
	if s := GetStatus(ctx, a, "main", paths); len(s.Changed) != 0 || s.Ahead != 1 {
		t.Fatalf("status after save = %+v", s)
	}
	if res := Publish(ctx, a, "main"); res.Pushed != 1 || res.Err != nil || res.Conflict {
		t.Fatalf("Publish = %+v", res)
	}

	// B takes it when syncing.
	if res := Sync(ctx, b, "main", paths); res.Pulled != 1 || res.Err != nil || res.FetchErr != nil {
		t.Fatalf("Sync = %+v", res)
	}
	eb.Reload()
	if v, _ := Get(eb.Files[2].Values, Path{"tel"}); v != "03-1111-1111" {
		t.Errorf("B tel = %v", v)
	}

	// Both change different files: B's publish rebases on A's commit.
	ea.Set(ea.Files[0], Path{"news", 0, "title"}, "A")
	Save(ctx, a, paths)
	Publish(ctx, a, "main")
	eb.Set(eb.Files[2], Path{"name"}, "B")
	Save(ctx, b, paths)
	if res := Publish(ctx, b, "main"); res.Pushed != 1 || res.Err != nil {
		t.Fatalf("Publish after A = %+v", res)
	}

	// Both change the same value: B's sync reports a conflict.
	Sync(ctx, a, "main", paths)
	ea.Reload()
	ea.Set(ea.Files[2], Path{"tel"}, "A")
	Save(ctx, a, paths)
	Publish(ctx, a, "main")
	eb.Set(eb.Files[2], Path{"tel"}, "B")
	Save(ctx, b, paths)
	if res := Sync(ctx, b, "main", paths); !res.Conflict || res.Ahead != 1 {
		t.Fatalf("Sync with a conflict = %+v", res)
	}
	if res := Publish(ctx, b, "main"); !res.Conflict {
		t.Fatalf("Publish with a conflict = %+v", res)
	}

	// Uncommitted changes stop the sync, and can be discarded.
	eb.Set(eb.Files[2], Path{"since"}, int64(1999))
	os.WriteFile(filepath.Join(b, "other.txt"), []byte("x"), 0o644)
	res := Sync(ctx, b, "main", paths)
	if !reflect.DeepEqual(res.Dirty, []string{"_data/info.toml"}) || !reflect.DeepEqual(res.Others, []string{"other.txt"}) || res.Pulled != 0 {
		t.Fatalf("Sync with changes = %+v", res)
	}
	if err := Discard(ctx, b, paths); err != nil {
		t.Fatal(err)
	}
	if got := read(t, b, "_data/info.toml"); strings.Contains(got, "1999") {
		t.Errorf("not discarded:\n%s", got)
	}

	// Another branch is refused.
	gitCmd(t, a, "switch", "-q", "-c", "other")
	if res := Sync(ctx, a, "main", paths); res.WrongBranch != "other" {
		t.Errorf("Sync on another branch = %+v", res)
	}
	os.WriteFile(filepath.Join(a, "x.txt"), []byte("x"), 0o644)
	gitCmd(t, a, "add", "x.txt")
	gitCmd(t, a, "commit", "-q", "-m", "x")
	if res := Publish(ctx, a, "main"); res.WrongBranch != "other" || res.Pushed != 0 {
		t.Errorf("Publish on another branch = %+v", res)
	}
}

func TestUntracked(t *testing.T) {
	ctx := context.Background()
	a, _ := clones(t)
	paths := []string{"_data/new.toml"}
	if err := os.WriteFile(filepath.Join(a, "_data", "new.toml"), []byte("x = 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if diff, err := Diff(ctx, a, paths); err != nil || !strings.Contains(diff, "+x = 1") {
		t.Fatalf("Diff = %q, %v", diff, err)
	}
	if err := Discard(ctx, a, paths); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(a, "_data", "new.toml")); !os.IsNotExist(err) {
		t.Errorf("not deleted: %v", err)
	}
}

func TestRun(t *testing.T) {
	ctx := context.Background()
	a, b := clones(t)
	c, err := schema.Load("../../examples/site")
	if err != nil {
		t.Fatal(err)
	}
	discard, save, publish := c.Actions[2], c.Actions[3], c.Actions[4]
	run := func(dir string, b schema.Action) RunResult { return Run(ctx, dir, "main", b.Run, b.OnError) }
	edit := func(dir, tel string) {
		e := Open(dir)
		e.Set(e.Files[2], Path{"tel"}, tel)
	}

	edit(a, "A")
	for _, b := range []schema.Action{save, publish} {
		if res := run(a, b); res.Err != nil {
			t.Fatal(res.Err)
		}
	}

	// B changes the same value: publishing fails and the rebase is undone.
	edit(b, "B")
	if res := run(b, save); res.Err != nil {
		t.Fatal(res.Err)
	}
	if res := run(b, publish); res.Err == nil {
		t.Fatal("no error with a conflict")
	}
	if got := read(t, b, "_data/info.toml"); strings.Contains(got, "<<<<") || !strings.Contains(got, `tel = "B"`) {
		t.Errorf("after the conflict:\n%s", got)
	}
	if s := GetStatus(ctx, b, "main", nil); s.Branch != "main" || s.Ahead != 1 {
		t.Errorf("status = %+v", s)
	}

	edit(b, "C")
	if res := run(b, discard); res.Err != nil || strings.Contains(read(t, b, "_data/info.toml"), `"C"`) {
		t.Errorf("discard = %+v", res)
	}

	// It stops at the first failure.
	res := Run(ctx, b, "main", [][]string{{"no-such-command"}, {"git", "tag", "x"}}, nil)
	if res.Err == nil || gitCmd(t, b, "tag") != "" {
		t.Errorf("Run = %+v", res)
	}
	gitCmd(t, b, "switch", "-q", "-c", "other")
	if res := Run(ctx, b, "main", [][]string{{"git", "tag", "x"}}, nil); res.WrongBranch != "other" || gitCmd(t, b, "tag") != "" {
		t.Errorf("Run on another branch = %+v", res)
	}
}

func TestChanges(t *testing.T) {
	ctx := context.Background()
	a, _ := clones(t)
	e := Open(a)
	news, info := e.Files[0], e.Files[2]
	p := Path{"news"}
	changes := func(f *File) *Changes {
		s := GetStatus(ctx, a, "main", e.Paths())
		b, ok := s.Committed[f.Spec.Path]
		if !ok {
			t.Fatalf("%s: no committed content: %+v", f.Spec.Path, s)
		}
		return f.Changes(b)
	}

	// Three elements, committed.
	e.AddElement(news, p)
	e.AddElement(news, p)
	e.Set(news, Path{"news", 1, "title"}, "one")
	e.Set(news, Path{"news", 2, "title"}, "two")
	if c := changes(news); !c.Changed(Path{"news", 1}) || !c.Changed(Path{"news", 1, "body"}) || c.Changed(Path{"news", 0}) {
		t.Errorf("new elements: %+v", c)
	}
	if _, err := Save(ctx, a, e.Paths()); err != nil {
		t.Fatal(err)
	}
	if c := changes(news); len(c.changed) != 0 || len(c.removed) != 0 {
		t.Errorf("after saving: %+v", c)
	}

	// Removing an element does not mark the ones after it.
	e.RemoveElement(news, p, 1)
	if c := changes(news); len(c.changed) != 0 || c.Removed(p) != 1 {
		t.Errorf("removed: %+v", c)
	}
	e.Set(news, Path{"news", 1, "title"}, "TWO")
	if c := changes(news); !c.Changed(Path{"news", 1, "title"}) || !c.Changed(Path{"news", 1}) || c.Changed(Path{"news", 1, "date"}) || c.Changed(Path{"news", 0}) {
		t.Errorf("edited: %+v", c)
	}

	// Back to the committed value: no mark.
	tel, _ := Get(info.Values, Path{"tel"})
	e.Set(info, Path{"tel"}, "1")
	if c := changes(info); !c.Changed(Path{"tel"}) || len(c.changed) != 1 {
		t.Errorf("tel: %+v", c)
	}
	e.Set(info, Path{"tel"}, tel)
	if c := changes(info); len(c.changed) != 0 {
		t.Errorf("tel set back: %+v", c)
	}

	// A file not committed yet is all new.
	if c := info.Changes(nil); !c.Changed(Path{"tel"}) {
		t.Errorf("not committed: %+v", c)
	}
}
