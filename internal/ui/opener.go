package ui

import (
	stdcontext "context"
	"errors"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/guigui-gui/guigui/basicwidget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// openScreen asks for the repository to edit.
type openScreen struct {
	guigui.DefaultWidget

	title        basicwidget.Text
	body         basicwidget.Text
	path         guigui.WidgetWithSize[*basicwidget.TextInput]
	chooseButton basicwidget.Button
	openButton   basicwidget.Button
	cancelButton basicwidget.Button
	errText      basicwidget.Text

	choosing bool
	// canCancel is whether there is a repository to go back to.
	canCancel bool

	row   []guigui.LinearLayoutItem
	items []guigui.LinearLayoutItem
}

func (o *openScreen) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	adder.AddWidget(&o.title)
	adder.AddWidget(&o.body)
	adder.AddWidget(&o.path)
	adder.AddWidget(&o.chooseButton)
	adder.AddWidget(&o.openButton)
	adder.AddWidget(&o.errText)
	s := stateOf(context, o)
	if s == nil {
		return nil
	}
	o.canCancel = s.dir != ""
	if o.canCancel {
		adder.AddWidget(&o.cancelButton)
	}
	o.cancelButton.SetText(s.T("cancel"))
	o.cancelButton.OnDown(func(context *guigui.Context) { s.cancelOpening() })

	var titleStyle basicwidget.TextStyle
	titleStyle.SetBold(true)
	titleStyle.SetScale(1.3)
	o.title.SetValue(s.T("open.title"))
	o.title.SetBaseStyle(&titleStyle)
	o.body.SetValue(s.T("open.body", schema.ConfigFile))
	o.body.SetMultiline(true)
	o.body.SetWrapMode(basicwidget.WrapModeNormal)

	ti := o.path.Widget()
	ti.SetPlaceholder(s.T("open.path"))
	ti.OnHandleButtonInput(nil)
	ti.OnValueChanged(func(context *guigui.Context, text string, committed bool) {
		// Losing the focus commits too, for example when pressing Cancel:
		// open only with Enter.
		if committed && inpututil.IsKeyJustPressed(ebiten.KeyEnter) && strings.TrimSpace(text) != "" {
			s.open(strings.TrimSpace(text))
		}
	})

	o.chooseButton.SetText(s.T("open.choose"))
	o.chooseButton.OnDown(func(context *guigui.Context) {
		if o.choosing {
			return
		}
		o.choosing = true
		prompt := s.T("open.title")
		s.background(func(ctx stdcontext.Context) func() {
			dir, err := chooseFolder(ctx, prompt)
			return func() {
				o.choosing = false
				if !s.showOpener() {
					return // canceled meanwhile
				}
				switch {
				case errors.Is(err, errNoChooser):
				case err != nil:
					s.openErr = err.Error()
				case dir != "":
					o.path.Widget().ForceSetValue(dir)
					s.open(dir)
				}
			}
		})
	})
	context.SetEnabled(&o.chooseButton, !o.choosing)

	o.openButton.SetText(s.T("open.open"))
	o.openButton.SetType(basicwidget.ButtonTypePrimary)
	o.openButton.OnDown(func(context *guigui.Context) {
		if dir := strings.TrimSpace(o.path.Widget().Value()); dir != "" {
			s.open(dir)
		}
	})

	o.errText.SetValue(s.openErr)
	var errStyle basicwidget.TextStyle
	errStyle.SetColor(basicwidget.TextColorFromTint(context, basicwidget.DangerTintColor()))
	o.errText.SetBaseStyle(&errStyle)
	return nil
}

func (o *openScreen) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	u := basicwidget.UnitSize(context)
	o.row = slices.Delete(o.row, 0, len(o.row))
	o.row = append(o.row,
		guigui.LinearLayoutItem{Widget: &o.path, Size: guigui.FlexibleSize(1)},
		guigui.LinearLayoutItem{Widget: &o.chooseButton},
		guigui.LinearLayoutItem{Widget: &o.openButton},
	)
	if o.canCancel {
		o.row = append(o.row, guigui.LinearLayoutItem{Widget: &o.cancelButton})
	}
	row := guigui.LinearLayout{Direction: guigui.LayoutDirectionHorizontal, Items: o.row, Gap: u / 4}
	o.items = slices.Delete(o.items, 0, len(o.items))
	o.items = append(o.items,
		guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)},
		guigui.LinearLayoutItem{Widget: &o.title},
		guigui.LinearLayoutItem{Widget: &o.body},
		guigui.LinearLayoutItem{Layout: &row},
		guigui.LinearLayoutItem{Widget: &o.errText},
		guigui.LinearLayoutItem{Size: guigui.FlexibleSize(2)},
	)
	b := widgetBounds.Bounds()
	// Keep the column readable on a wide window.
	if w := 24 * u; b.Dx() > w {
		b.Min.X += (b.Dx() - w) / 2
		b.Max.X = b.Min.X + w
	}
	(guigui.LinearLayout{
		Direction: guigui.LayoutDirectionVertical,
		Items:     o.items,
		Gap:       u / 2,
		Padding:   guigui.Padding{Start: u, End: u},
	}).LayoutWidgets(context, b, layouter)
}
