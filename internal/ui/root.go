// Package ui is the graphical user interface of tomleditor, built with
// Guigui.
package ui

import (
	"image"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/guigui-gui/guigui/basicwidget"
	_ "github.com/guigui-gui/guigui/basicwidget/cjkfont"

	"github.com/TomoCLINIC/tomleditor/internal/i18n"
)

// Root is the root widget of tomleditor.
type Root struct {
	guigui.DefaultWidget

	background basicwidget.Background
	opener     openScreen
	sidebar    sidebar
	toolbar    toolbar
	statusText basicwidget.Text
	message    basicwidget.Text
	form       formPanel
	dialogs    dialogs

	state *State
	// initialDir is opened at the first tick.
	initialDir string
	started    bool

	items []guigui.LinearLayoutItem
	main  []guigui.LinearLayoutItem
}

// NewRoot returns the root widget. dir is the repository to open first;
// with "", the one opened last time is used.
func NewRoot(dir string) *Root {
	if dir == "" {
		dir = loadLastDir()
	}
	return &Root{state: newState(), initialDir: dir}
}

func (r *Root) Env(context *guigui.Context, key guigui.EnvKey, source *guigui.EnvSource) (any, bool) {
	if key == envKeyState {
		return r.state, true
	}
	return nil, false
}

func (r *Root) WriteStateKey(context *guigui.Context, w *guigui.StateKeyWriter) {
	w.WriteInt(r.state.generation)
	if r.state.editor != nil {
		w.WriteInt(r.state.editor.Generation)
	}
}

func (r *Root) Tick(context *guigui.Context, widgetBounds *guigui.WidgetBounds) error {
	s := r.state
	if !r.started {
		r.started = true
		if r.initialDir != "" {
			s.open(r.initialDir)
			if s.openErr != "" && r.initialDir == loadLastDir() {
				// Do not complain about the folder of last time.
				s.openErr = ""
			}
			r.state.generation++
		}
	}
	s.applyResults()
	return nil
}

func (r *Root) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	s := r.state
	s.lang = i18n.FromTag(context.FirstLocale())

	adder.AddWidget(&r.background)
	if s.showOpener() {
		adder.AddWidget(&r.opener)
		context.SetWindowTitle("tomleditor")
		return nil
	}
	context.SetWindowTitle("tomleditor — " + s.dir)
	adder.AddWidget(&r.sidebar)
	adder.AddWidget(&r.toolbar)
	adder.AddWidget(&r.statusText)
	adder.AddWidget(&r.message)
	adder.AddWidget(&r.form)
	adder.AddWidget(&r.dialogs)

	r.statusText.SetValue(r.statusLine())
	r.statusText.SetMultiline(true)
	r.statusText.SetWrapMode(basicwidget.WrapModeNormal)
	var statusStyle basicwidget.TextStyle
	statusStyle.SetScale(0.9)
	r.statusText.SetBaseStyle(&statusStyle)

	msg := s.message
	if s.busy != "" {
		msg = s.T(s.busy)
	}
	r.message.SetValue(msg)
	r.message.SetMultiline(true)
	r.message.SetWrapMode(basicwidget.WrapModeAnywhere)
	r.message.SetSelectable(true)
	var msgStyle basicwidget.TextStyle
	switch {
	case s.busy != "":
		msgStyle.SetColor(basicwidget.TextColorFromTint(context, basicwidget.InfoTintColor()))
	case s.isError:
		msgStyle.SetColor(basicwidget.TextColorFromTint(context, basicwidget.DangerTintColor()))
	default:
		msgStyle.SetColor(basicwidget.TextColorFromTint(context, basicwidget.SuccessTintColor()))
	}
	r.message.SetBaseStyle(&msgStyle)
	return nil
}

func (r *Root) statusLine() string {
	s := r.state
	if s.editor == nil {
		return ""
	}
	var parts []string
	if s.status.Branch != "" {
		parts = append(parts, s.T("status.branch", s.status.Branch))
	}
	switch {
	case len(s.status.Changed) > 0:
		parts = append(parts, s.T("status.unsaved", len(s.status.Changed)))
	}
	if s.status.Ahead > 0 {
		parts = append(parts, s.T("status.unpublished", s.status.Ahead))
	}
	if len(s.status.Changed) == 0 && s.status.Ahead == 0 && s.status.Branch != "" {
		parts = append(parts, s.T("status.clean"))
	}
	line := strings.Join(parts, "  ·  ")
	if s.blocked() {
		line += "\n" + s.T("status.problems")
	}
	return line
}

func (r *Root) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	b := widgetBounds.Bounds()
	layouter.LayoutWidget(&r.background, b)
	if r.state.showOpener() {
		layouter.LayoutWidget(&r.opener, b)
		return
	}
	layouter.LayoutWidget(&r.dialogs, b)

	u := basicwidget.UnitSize(context)
	r.main = slices.Delete(r.main, 0, len(r.main))
	r.main = append(r.main,
		guigui.LinearLayoutItem{Widget: &r.toolbar},
		guigui.LinearLayoutItem{Widget: &r.statusText},
		guigui.LinearLayoutItem{Widget: &r.message},
		guigui.LinearLayoutItem{Widget: &r.form, Size: guigui.FlexibleSize(1)},
	)
	mainLayout := guigui.LinearLayout{
		Direction: guigui.LayoutDirectionVertical,
		Items:     r.main,
		Gap:       u / 3,
		Padding:   guigui.Padding{Start: u / 2, Top: u / 2, End: u / 2, Bottom: u / 2},
	}
	r.items = slices.Delete(r.items, 0, len(r.items))
	r.items = append(r.items,
		guigui.LinearLayoutItem{Widget: &r.sidebar, Size: guigui.FixedSize(9 * u)},
		guigui.LinearLayoutItem{Layout: &mainLayout, Size: guigui.FlexibleSize(1)},
	)
	(guigui.LinearLayout{
		Direction: guigui.LayoutDirectionHorizontal,
		Items:     r.items,
	}).LayoutWidgets(context, b, layouter)
}

// sidebar lists the files.
type sidebar struct {
	guigui.DefaultWidget

	panel   basicwidget.Panel
	content sidebarContent
}

func (s *sidebar) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	adder.AddWidget(&s.panel)
	s.panel.SetStyle(basicwidget.PanelStyleSide)
	s.panel.SetBorders(basicwidget.PanelBorders{End: true})
	s.panel.SetContent(&s.content)
	return nil
}

func (s *sidebar) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	s.content.size = widgetBounds.Bounds().Size()
	layouter.LayoutWidget(&s.panel, widgetBounds.Bounds())
}

type sidebarContent struct {
	guigui.DefaultWidget

	list       basicwidget.List[int]
	openButton basicwidget.Button

	size  image.Point
	items []guigui.LinearLayoutItem
}

func (c *sidebarContent) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	adder.AddWidget(&c.list)
	adder.AddWidget(&c.openButton)
	s := stateOf(context, c)
	if s == nil {
		return nil
	}
	var items []basicwidget.ListItem[int]
	if s.editor != nil {
		for i, f := range s.editor.Files {
			text := f.Spec.Label.Get(s.lang.Code())
			if text == "" {
				text = f.Spec.Path
			}
			if f.Err != nil || len(f.Problems) > 0 {
				text = "⚠ " + text
			}
			items = append(items, basicwidget.ListItem[int]{Text: text, Value: i})
		}
	}
	c.list.SetStyle(basicwidget.ListStyleSidebar)
	c.list.SetItems(items)
	c.list.SetItemHeight(basicwidget.UnitSize(context))
	c.list.SelectItemByValue(s.selected)
	c.list.OnItemSelected(func(context *guigui.Context, index int) {
		if item, ok := c.list.ItemByIndex(index); ok {
			s.selected = item.Value
		}
	})
	context.SetEnabled(&c.list, s.busy == "")

	c.openButton.SetText(s.T("open.other"))
	c.openButton.OnDown(func(context *guigui.Context) {
		s.startOpening()
	})
	context.SetEnabled(&c.openButton, s.busy == "")
	return nil
}

func (c *sidebarContent) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	u := basicwidget.UnitSize(context)
	c.items = slices.Delete(c.items, 0, len(c.items))
	c.items = append(c.items,
		guigui.LinearLayoutItem{Widget: &c.list, Size: guigui.FlexibleSize(1)},
		guigui.LinearLayoutItem{Widget: &c.openButton},
	)
	(guigui.LinearLayout{
		Direction: guigui.LayoutDirectionVertical,
		Items:     c.items,
		Gap:       u / 2,
		Padding:   guigui.Padding{Bottom: u / 2, Start: u / 2, End: u / 2},
	}).LayoutWidgets(context, widgetBounds.Bounds(), layouter)
}

func (c *sidebarContent) Measure(context *guigui.Context, constraints guigui.Constraints) image.Point {
	return c.size
}

// toolbar has the buttons for git.
type toolbar struct {
	guigui.DefaultWidget

	syncButton    basicwidget.Button
	diffButton    basicwidget.Button
	discardButton basicwidget.Button
	saveButton    basicwidget.Button
	publishButton basicwidget.Button

	// custom are the buttons of the configuration, shown after the standard
	// ones.
	custom guigui.WidgetSlice[*basicwidget.Button]

	items []guigui.LinearLayoutItem
}

func (t *toolbar) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	s := stateOf(context, t)
	if s == nil {
		return nil
	}
	adder.AddWidget(&t.syncButton)
	adder.AddWidget(&t.diffButton)
	adder.AddWidget(&t.discardButton)
	adder.AddWidget(&t.saveButton)
	adder.AddWidget(&t.publishButton)
	idle := s.busy == "" && s.editor != nil && s.editor.Err == nil
	changed := len(s.status.Changed) > 0
	unwritten := idle && s.blocked()

	t.syncButton.SetText(s.T("sync"))
	t.syncButton.OnDown(func(context *guigui.Context) { s.sync() })
	context.SetEnabled(&t.syncButton, s.busy == "" && !unwritten)

	t.diffButton.SetText(s.T("diff"))
	t.diffButton.OnDown(func(context *guigui.Context) { s.showDiff() })
	context.SetEnabled(&t.diffButton, idle && changed)

	t.discardButton.SetText(s.T("discard"))
	styleButton(&t.discardButton, "danger")
	t.discardButton.OnDown(func(context *guigui.Context) {
		s.dialog = dialogDiscard
		s.generation++
	})
	context.SetEnabled(&t.discardButton, idle && (changed || unwritten))

	t.saveButton.SetText(s.T("save"))
	t.saveButton.SetType(basicwidget.ButtonTypePrimary)
	t.saveButton.OnDown(func(context *guigui.Context) { s.save() })
	context.SetEnabled(&t.saveButton, idle && (changed || unwritten))

	t.publishButton.SetText(s.T("publish"))
	t.publishButton.SetType(basicwidget.ButtonTypePrimary)
	t.publishButton.OnDown(func(context *guigui.Context) { s.publish() })
	context.SetEnabled(&t.publishButton, idle && s.status.Ahead > 0)

	buttons := s.buttons()
	t.custom.SetLen(len(buttons))
	for i, w := range t.custom.All() {
		b := buttons[i]
		adder.AddWidget(w)
		w.SetText(b.Label.Get(s.lang.Code()))
		styleButton(w, b.Style)
		w.OnDown(func(context *guigui.Context) { s.press(b) })
		context.SetEnabled(w, s.canPress(&b))
	}
	return nil
}

// styleButton applies the style of a button of the configuration.
func styleButton(w *basicwidget.Button, style string) {
	w.SetType(basicwidget.ButtonTypeNormal)
	w.SetTintColor(nil)
	switch style {
	case "primary":
		w.SetType(basicwidget.ButtonTypePrimary)
	case "danger":
		w.SetTintColor(basicwidget.DangerTintColor())
	}
}

func (t *toolbar) layout(context *guigui.Context) guigui.LinearLayout {
	u := basicwidget.UnitSize(context)
	t.items = slices.Delete(t.items, 0, len(t.items))
	t.items = append(t.items,
		guigui.LinearLayoutItem{Widget: &t.syncButton},
		guigui.LinearLayoutItem{Widget: &t.diffButton},
		guigui.LinearLayoutItem{Widget: &t.discardButton},
		guigui.LinearLayoutItem{Size: guigui.FixedSize(u / 2)},
		guigui.LinearLayoutItem{Widget: &t.saveButton},
		guigui.LinearLayoutItem{Widget: &t.publishButton},
	)
	if t.custom.Len() > 0 {
		t.items = append(t.items, guigui.LinearLayoutItem{Size: guigui.FixedSize(u / 2)})
		for _, w := range t.custom.All() {
			t.items = append(t.items, guigui.LinearLayoutItem{Widget: w})
		}
	}
	t.items = append(t.items, guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
	return guigui.LinearLayout{
		Direction: guigui.LayoutDirectionHorizontal,
		Items:     t.items,
		Gap:       u / 4,
	}
}

func (t *toolbar) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	t.layout(context).LayoutWidgets(context, widgetBounds.Bounds(), layouter)
}

func (t *toolbar) Measure(context *guigui.Context, constraints guigui.Constraints) image.Point {
	return t.layout(context).Measure(context, constraints)
}
