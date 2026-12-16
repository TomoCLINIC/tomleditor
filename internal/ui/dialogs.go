package ui

import (
	"image"
	"slices"
	"strings"

	"github.com/guigui-gui/guigui"
	"github.com/guigui-gui/guigui/basicwidget"
)

// dialogs shows the dialog of State.dialog in a popup.
type dialogs struct {
	guigui.DefaultWidget

	popup   basicwidget.Popup
	content dialogContent
}

func (d *dialogs) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	adder.AddWidget(&d.popup)
	s := stateOf(context, d)
	if s == nil {
		return nil
	}
	d.popup.SetContent(&d.content)
	d.popup.SetModal(true)
	d.popup.SetBackgroundDark(true)
	d.popup.SetCloseByClickingOutside(s.dialog == dialogDiff)
	d.popup.SetAnimated(true)
	d.popup.SetOpen(s.dialog != dialogNone)
	d.popup.OnClose(func(context *guigui.Context, reason basicwidget.PopupCloseReason) {
		s.dialog = dialogNone
	})
	return nil
}

func (d *dialogs) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	s := stateOf(context, d)
	app := context.AppBounds()
	u := basicwidget.UnitSize(context)
	size := image.Pt(16*u, 8*u)
	if s != nil && s.dialog == dialogDiff {
		size = image.Pt(app.Dx()*9/10, app.Dy()*8/10)
	}
	d.popup.SetBackgroundBounds(app)
	min := image.Pt(app.Min.X+(app.Dx()-size.X)/2, app.Min.Y+(app.Dy()-size.Y)/2)
	layouter.LayoutWidget(&d.popup, image.Rectangle{Min: min, Max: min.Add(size)})
}

type dialogContent struct {
	guigui.DefaultWidget

	title     basicwidget.Text
	body      basicwidget.Text
	diff      basicwidget.TextInput
	nameText  basicwidget.Text
	name      basicwidget.TextInput
	emailText basicwidget.Text
	email     basicwidget.TextInput
	form      basicwidget.Form
	ok        basicwidget.Button
	cancel    basicwidget.Button

	shownDiff string
	kind      dialogKind

	buttons []guigui.LinearLayoutItem
	items   []guigui.LinearLayoutItem
}

func (c *dialogContent) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	s := stateOf(context, c)
	if s == nil {
		return nil
	}
	// Keep the content of a closing dialog while it fades out.
	if s.dialog != dialogNone {
		c.kind = s.dialog
	}
	adder.AddWidget(&c.title)
	adder.AddWidget(&c.ok)
	switch c.kind {
	case dialogDiff:
		adder.AddWidget(&c.diff)
	case dialogConfirm, dialogDiscard:
		adder.AddWidget(&c.body)
		adder.AddWidget(&c.cancel)
	case dialogIdentity:
		adder.AddWidget(&c.body)
		adder.AddWidget(&c.form)
		adder.AddWidget(&c.cancel)
	}

	var titleStyle basicwidget.TextStyle
	titleStyle.SetBold(true)
	titleStyle.SetScale(1.15)
	c.title.SetBaseStyle(&titleStyle)
	c.body.SetMultiline(true)
	c.body.SetWrapMode(basicwidget.WrapModeNormal)
	c.cancel.SetText(s.T("cancel"))
	c.cancel.OnDown(func(context *guigui.Context) { s.dialog = dialogNone })
	c.ok.SetTintColor(nil)
	c.ok.SetType(basicwidget.ButtonTypePrimary)

	switch c.kind {
	case dialogDiff:
		c.title.SetValue(s.diffTitle)
		c.diff.SetMultiline(true)
		c.diff.SetEditable(false)
		c.diff.SetWrapMode(basicwidget.WrapModeAnywhere)
		if c.shownDiff != s.diffText {
			c.shownDiff = s.diffText
			c.diff.ForceSetValue(s.diffText)
		}
		var style basicwidget.TextStyle
		style.SetScale(0.9)
		c.diff.SetBaseStyle(&style)
		c.diff.SetOverrideStyles(diffStyles(context, s.diffText), false)
		c.ok.SetText(s.T("close"))
		c.ok.SetType(basicwidget.ButtonTypeNormal)
		c.ok.OnDown(func(context *guigui.Context) { s.dialog = dialogNone })
	case dialogConfirm:
		b := s.pressed
		c.title.SetValue(b.Label.Get(s.lang.Code()))
		c.body.SetValue(b.Confirm.Get(s.lang.Code()))
		c.ok.SetText(b.Label.Get(s.lang.Code()))
		styleButton(&c.ok, b.Style)
		c.ok.OnDown(func(context *guigui.Context) { s.runButton(b) })
	case dialogDiscard:
		c.title.SetValue(s.T("discard.title"))
		c.body.SetValue(s.T("discard.body"))
		c.ok.SetText(s.T("discard"))
		styleButton(&c.ok, "danger")
		c.ok.OnDown(func(context *guigui.Context) { s.discard() })
	case dialogIdentity:
		c.title.SetValue(s.T("identity.title"))
		c.body.SetValue(s.T("identity.body"))
		c.nameText.SetValue(s.T("identity.name"))
		c.emailText.SetValue(s.T("identity.email"))
		c.form.SetItems([]basicwidget.FormItem{
			{PrimaryWidget: &c.nameText, SecondaryWidget: &c.name},
			{PrimaryWidget: &c.emailText, SecondaryWidget: &c.email},
		})
		c.ok.SetText(s.T("save"))
		c.ok.OnDown(func(context *guigui.Context) {
			name, email := strings.TrimSpace(c.name.Value()), strings.TrimSpace(c.email.Value())
			if name == "" || email == "" {
				c.email.SetError(true)
				c.email.SetSupportText(s.T("identity.missing"))
				return
			}
			s.setIdentity(name, email)
		})
	}
	return nil
}

// diffStyles colors the added and removed lines of a diff.
func diffStyles(context *guigui.Context, diff string) *basicwidget.TextStyles {
	var styles basicwidget.TextStyles
	added := basicwidget.TextColorFromTint(context, basicwidget.SuccessTintColor())
	removed := basicwidget.TextColorFromTint(context, basicwidget.DangerTintColor())
	pos := 0
	for _, line := range strings.SplitAfter(diff, "\n") {
		switch {
		case strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
		case strings.HasPrefix(line, "+"):
			styles.SetColorInRange(pos, pos+len(line), added)
		case strings.HasPrefix(line, "-"):
			styles.SetColorInRange(pos, pos+len(line), removed)
		}
		pos += len(line)
	}
	return &styles
}

func (c *dialogContent) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	u := basicwidget.UnitSize(context)
	c.buttons = slices.Delete(c.buttons, 0, len(c.buttons))
	c.buttons = append(c.buttons, guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
	if c.kind != dialogDiff {
		c.buttons = append(c.buttons, guigui.LinearLayoutItem{Widget: &c.cancel})
	}
	c.buttons = append(c.buttons, guigui.LinearLayoutItem{Widget: &c.ok})
	buttons := guigui.LinearLayout{Direction: guigui.LayoutDirectionHorizontal, Items: c.buttons, Gap: u / 2}

	c.items = slices.Delete(c.items, 0, len(c.items))
	c.items = append(c.items, guigui.LinearLayoutItem{Widget: &c.title})
	switch c.kind {
	case dialogDiff:
		c.items = append(c.items, guigui.LinearLayoutItem{Widget: &c.diff, Size: guigui.FlexibleSize(1)})
	case dialogConfirm, dialogDiscard:
		c.items = append(c.items,
			guigui.LinearLayoutItem{Widget: &c.body},
			guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
	case dialogIdentity:
		c.items = append(c.items,
			guigui.LinearLayoutItem{Widget: &c.body},
			guigui.LinearLayoutItem{Widget: &c.form},
			guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
	}
	c.items = append(c.items, guigui.LinearLayoutItem{Layout: &buttons})
	(guigui.LinearLayout{
		Direction: guigui.LayoutDirectionVertical,
		Items:     c.items,
		Gap:       u / 2,
		Padding:   guigui.Padding{Start: u, Top: u, End: u, Bottom: u},
	}).LayoutWidgets(context, widgetBounds.Bounds(), layouter)
}
