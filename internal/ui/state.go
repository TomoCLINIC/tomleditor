package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/guigui-gui/guigui"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/git"
	"github.com/TomoCLINIC/tomleditor/internal/i18n"
	"github.com/TomoCLINIC/tomleditor/internal/preview"
	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

var envKeyState = guigui.GenerateEnvKey()

func stateOf(context *guigui.Context, w guigui.Widget) *State {
	v, ok := context.Env(w, envKeyState)
	if !ok {
		return nil
	}
	s, _ := v.(*State)
	return s
}

// State is what the user interface shows. It is changed on the main
// goroutine only: background work hands its results over through results.
type State struct {
	lang i18n.Lang

	// dir is the repository being edited; "" shows the screen to open one.
	dir      string
	openErr  string
	editor   *app.Editor
	selected int
	status   app.Status
	// statusSeq numbers the status refreshes, so that an older one
	// finishing late does not overwrite a newer status.
	statusSeq int

	// drafts are the inputs whose text cannot be converted to a value, by
	// draftKey. Their values are not set, so nothing may be saved until
	// they are fixed.
	drafts map[string]draft
	// loads changes whenever the values are read again, so that the inputs
	// show them instead of what was typed.
	loads int

	// busy is the message key of the background work in progress.
	busy    string
	message string
	isError bool

	dialog   dialogKind
	diffText string

	preview      *preview.Server
	previewReady bool

	results chan func()
	// generation changes whenever the state changes outside of event
	// handlers, so that the root widget rebuilds.
	generation int
}

type dialogKind int

const (
	dialogNone dialogKind = iota
	dialogDiff
	dialogDiscard
	dialogIdentity
)

func newState() *State {
	return &State{results: make(chan func(), 16)}
}

// T translates a message.
func (s *State) T(key string, args ...any) string {
	return s.lang.T(key, args...)
}

func (s *State) setMessage(msg string, isError bool) {
	s.message, s.isError = msg, isError
	s.generation++
}

func (s *State) setError(err error) {
	s.setMessage(s.T("error", err.Error()), true)
}

// run does work in the background, showing busy meanwhile. work returns a
// function that applies its result on the main goroutine.
func (s *State) run(busy string, work func(ctx context.Context) func()) {
	if s.busy != "" {
		return
	}
	s.busy = busy
	s.message, s.isError = "", false
	s.generation++
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		apply := work(ctx)
		s.results <- func() {
			s.busy = ""
			apply()
		}
	}()
}

// background does work without showing busy, like refreshing the status.
func (s *State) background(work func(ctx context.Context) func()) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		s.results <- work(ctx)
	}()
}

// applyResults applies the results of background work. It is called every
// tick on the main goroutine.
func (s *State) applyResults() {
	for {
		select {
		case f := <-s.results:
			f()
			s.generation++
		default:
			return
		}
	}
}

func (s *State) branch() string {
	if s.editor != nil && s.editor.Config != nil {
		return s.editor.Config.Repository.Branch
	}
	return "main"
}

func (s *State) paths() []string {
	if s.editor == nil {
		return nil
	}
	return s.editor.Paths()
}

// draft is the text of an input that cannot be converted to a value.
type draft struct {
	file string
	path app.Path
	text string
	err  parseError
}

// pathKey formats p so that different paths never give the same string,
// unlike Path.String (a key "a.b" and the keys "a" and "b").
func pathKey(p app.Path) string {
	return fmt.Sprintf("%#v", []any(p))
}

func draftKey(f *app.File, p app.Path) string {
	return f.Spec.Path + "\x00" + pathKey(p)
}

func (s *State) draft(f *app.File, p app.Path) (draft, bool) {
	d, ok := s.drafts[draftKey(f, p)]
	return d, ok
}

// setDraft records the text of an input, or forgets it when perr is "".
func (s *State) setDraft(f *app.File, p app.Path, text string, perr parseError) {
	if perr == "" {
		delete(s.drafts, draftKey(f, p))
	} else {
		if s.drafts == nil {
			s.drafts = map[string]draft{}
		}
		s.drafts[draftKey(f, p)] = draft{file: f.Spec.Path, path: slices.Clone(p), text: text, err: perr}
	}
	s.generation++
}

// resetInputs makes the inputs show the values again, forgetting the
// drafts.
func (s *State) resetInputs() {
	s.drafts = nil
	s.loads++
	s.generation++
}

// blocked reports whether saving, publishing or syncing must wait: some
// input is not written to its file, or a file that cannot be read has
// changes.
func (s *State) blocked() bool {
	if s.editor == nil {
		return false
	}
	if s.editor.Unwritten() || len(s.drafts) > 0 {
		return true
	}
	for _, f := range s.editor.Files {
		if f.Err != nil && slices.Contains(s.status.Changed, f.Spec.Path) {
			return true
		}
	}
	return false
}

func (s *State) currentFile() *app.File {
	if s.editor == nil || s.selected < 0 || s.selected >= len(s.editor.Files) {
		return nil
	}
	return s.editor.Files[s.selected]
}

// open checks dir and opens it: it syncs with origin first, then loads the
// configuration, as the configuration itself may change with the sync.
func (s *State) open(dir string) {
	s.openErr = ""
	s.generation++
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		s.openErr = s.T("open.not_found")
		return
	}
	root, err := (&git.Repo{Dir: dir}).Root(context.Background())
	if err != nil {
		if errors.Is(err, git.ErrNotFound) {
			s.openErr = s.T("open.no_git")
		} else {
			s.openErr = s.T("open.not_git")
		}
		return
	}
	saveLastDir(root)
	s.stopPreview()
	s.dir = root
	s.editor = nil
	s.selected = 0
	s.status = app.Status{}
	s.sync()
}

// closeRepository goes back to the screen to open a repository.
func (s *State) closeRepository() {
	s.stopPreview()
	s.dir = ""
	s.editor = nil
	s.message = ""
	s.generation++
}

func (s *State) sync() {
	dir := s.dir
	// Before the first sync, the configuration has not been read yet.
	branch, paths := "main", s.paths()
	if c, err := schema.Load(dir); err == nil {
		branch = c.Repository.Branch
		paths = nil
		for _, f := range c.Files {
			paths = append(paths, f.Path)
		}
	}
	s.run("busy.sync", func(ctx context.Context) func() {
		res := app.Sync(ctx, dir, branch, paths)
		return func() {
			if s.dir != dir {
				return
			}
			s.reload()
			s.showSyncResult(res)
		}
	})
}

func (s *State) showSyncResult(res app.SyncResult) {
	var msgs []string
	isError := false
	switch {
	case res.WrongBranch != "":
		msgs, isError = append(msgs, s.T("sync.wrong_branch", res.WrongBranch, s.branch())), true
	case res.FetchErr != nil:
		msgs, isError = append(msgs, s.T("sync.fetch_error")), true
	case res.Err != nil:
		msgs, isError = append(msgs, s.T("error", res.Err.Error())), true
	case res.Conflict:
		msgs, isError = append(msgs, s.T("sync.conflict")), true
	case len(res.Dirty) > 0:
		msgs = append(msgs, s.T("sync.dirty"))
	case res.Pulled > 0:
		msgs = append(msgs, s.T("sync.pulled", res.Pulled))
	default:
		msgs = append(msgs, s.T("sync.done"))
	}
	if res.Ahead > 0 && !res.Conflict {
		msgs = append(msgs, s.T("sync.ahead", res.Ahead))
	}
	if len(res.Others) > 0 {
		msgs = append(msgs, s.T("sync.others", strings.Join(res.Others, ", ")))
	}
	s.setMessage(strings.Join(msgs, "\n"), isError)
}

// reload reads the configuration and the files again, and refreshes the
// status.
func (s *State) reload() {
	if s.editor == nil {
		s.editor = app.Open(s.dir)
	} else {
		s.editor.Reload()
	}
	if s.selected >= len(s.editor.Files) {
		s.selected = 0
	}
	s.resetInputs()
	s.refreshStatus()
}

func (s *State) refreshStatus() {
	dir, branch, paths := s.dir, s.branch(), s.paths()
	s.statusSeq++
	seq := s.statusSeq
	s.background(func(ctx context.Context) func() {
		st := app.GetStatus(ctx, dir, branch, paths)
		return func() {
			if s.dir == dir && s.statusSeq == seq {
				s.status = st
			}
		}
	})
}

// setStatus sets a status got after a save or a publish, discarding the
// refreshes started before.
func (s *State) setStatus(st app.Status) {
	s.statusSeq++
	s.status = st
}

// set changes a value, unless it is the same.
func (s *State) set(f *app.File, p app.Path, v any) {
	cur, ok := app.Get(f.Values, p)
	if (!ok && (v == nil || v == "")) || (ok && reflect.DeepEqual(cur, v)) {
		return
	}
	s.editor.Set(f, p, v)
	s.afterEdit(f)
}

func (s *State) addElement(f *app.File, p app.Path) {
	s.editor.AddElement(f, p)
	s.afterEdit(f)
}

func (s *State) removeElement(f *app.File, p app.Path, i int) {
	s.editor.RemoveElement(f, p, i)
	// The elements after it move: their drafts would show in the wrong
	// element. Forget the drafts of this array, and rebind the inputs.
	for k, d := range s.drafts {
		if d.file == f.Spec.Path && len(d.path) > len(p) && pathKey(d.path[:len(p)]) == pathKey(p) {
			delete(s.drafts, k)
		}
	}
	s.loads++
	s.afterEdit(f)
}

func (s *State) afterEdit(f *app.File) {
	s.generation++
	if f.WriteErr != nil {
		s.setError(f.WriteErr)
	} else if s.isError {
		s.setMessage("", false)
	}
	s.refreshStatus()
}

func (s *State) save() {
	if s.blocked() {
		s.setMessage(s.T("save.problems"), true)
		return
	}
	if s.status.NoIdentity {
		s.dialog = dialogIdentity
		s.generation++
		return
	}
	dir, branch, paths := s.dir, s.branch(), s.paths()
	s.run("busy.save", func(ctx context.Context) func() {
		ok, err := app.Save(ctx, dir, paths)
		st := app.GetStatus(ctx, dir, branch, paths)
		return func() {
			if s.dir != dir {
				return
			}
			s.setStatus(st)
			switch {
			case err != nil:
				s.setError(err)
			case !ok:
				s.setMessage(s.T("save.nothing"), false)
			default:
				s.setMessage(s.T("save.done"), false)
			}
		}
	})
}

func (s *State) setIdentityAndSave(name, email string) {
	dir := s.dir
	s.dialog = dialogNone
	s.run("busy.save", func(ctx context.Context) func() {
		err := app.SetIdentity(ctx, dir, name, email)
		return func() {
			if err != nil {
				s.setError(err)
				return
			}
			s.status.NoIdentity = false
			s.save()
		}
	})
}

func (s *State) publish() {
	if s.blocked() || len(s.status.Changed) > 0 {
		s.setMessage(s.T("publish.unsaved"), true)
		return
	}
	dir, branch, paths := s.dir, s.branch(), s.paths()
	s.run("busy.publish", func(ctx context.Context) func() {
		res := app.Publish(ctx, dir, branch)
		st := app.GetStatus(ctx, dir, branch, paths)
		return func() {
			if s.dir != dir {
				return
			}
			// The files may have changed with a rebase, even when the push
			// failed afterwards.
			s.editor.Reload()
			s.resetInputs()
			s.setStatus(st)
			switch {
			case res.WrongBranch != "":
				s.setMessage(s.T("sync.wrong_branch", res.WrongBranch, s.branch()), true)
			case res.Err != nil:
				s.setError(res.Err)
			case res.Conflict:
				s.setMessage(s.T("publish.conflict"), true)
			case res.Pushed == 0:
				s.setMessage(s.T("publish.nothing"), false)
			default:
				s.setMessage(s.T("publish.done", res.Pushed), false)
			}
		}
	})
}

func (s *State) discard() {
	s.dialog = dialogNone
	dir, paths := s.dir, s.paths()
	s.run("busy.discard", func(ctx context.Context) func() {
		err := app.Discard(ctx, dir, paths)
		return func() {
			s.reload()
			if err != nil {
				s.setError(err)
				return
			}
			s.setMessage(s.T("discard.done"), false)
		}
	})
}

func (s *State) showDiff() {
	dir, paths := s.dir, s.paths()
	s.run("busy.diff", func(ctx context.Context) func() {
		diff, err := app.Diff(ctx, dir, paths)
		return func() {
			if err != nil {
				s.setError(err)
				return
			}
			if strings.TrimSpace(diff) == "" {
				diff = s.T("diff.none")
			}
			s.diffText = diff
			s.dialog = dialogDiff
		}
	})
}

func (s *State) togglePreview() {
	if s.preview != nil {
		s.stopPreview()
		return
	}
	c := s.editor.Config
	if c == nil || len(c.Preview.Command) == 0 {
		s.setMessage(s.T("preview.none"), true)
		return
	}
	srv, err := preview.Start(s.dir, c.Preview.Command)
	if err != nil {
		s.setMessage(s.T("preview.failed", err.Error()), true)
		return
	}
	s.preview, s.previewReady = srv, false
	s.setMessage(s.T("preview.started"), false)
	url := c.Preview.URL
	if url == "" {
		return
	}
	s.background(func(ctx context.Context) func() {
		ctx, cancel := context.WithTimeout(ctx, 55*time.Second)
		defer cancel()
		err := srv.WaitReady(ctx, url)
		if err != nil && !errors.Is(err, context.DeadlineExceeded) {
			// It exited, or the URL is wrong: do not leave it running.
			srv.Stop()
		}
		return func() {
			if s.preview != srv {
				return
			}
			switch {
			case errors.Is(err, context.DeadlineExceeded):
				s.setMessage(s.T("preview.timeout"), true)
			case err != nil:
				s.setMessage(s.T("preview.exited", lastLine(srv.Output(), err)), true)
				s.preview = nil
			default:
				s.previewReady = true
				if err := preview.OpenURL(url); err != nil {
					s.setError(err)
					return
				}
				s.setMessage(s.T("preview.opened", url), false)
			}
		}
	})
}

func lastLine(output string, err error) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if l := strings.TrimSpace(lines[len(lines)-1]); l != "" {
		return l
	}
	return err.Error()
}

func (s *State) stopPreview() {
	if s.preview == nil {
		return
	}
	s.preview.Stop()
	s.preview = nil
	s.generation++
}

// checkPreview notices a preview command that stopped by itself.
func (s *State) checkPreview() {
	if s.preview == nil {
		return
	}
	if exited, err := s.preview.Exited(); exited {
		if err == nil {
			err = errors.New("exited")
		}
		s.setMessage(s.T("preview.exited", lastLine(s.preview.Output(), err)), true)
		s.preview = nil
	}
}
