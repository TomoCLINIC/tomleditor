package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/guigui-gui/guigui"
	"github.com/guigui-gui/guigui/basicwidget"
	"github.com/guigui-gui/guigui/basicwidget/basicwidgetdraw"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/TomoCLINIC/tomleditor/internal/app"
	"github.com/TomoCLINIC/tomleditor/internal/schema"
)

// formPanel scrolls the form of the selected file.
type formPanel struct {
	guigui.DefaultWidget

	panel   basicwidget.Panel
	content formContent
	errText basicwidget.Text
}

func (p *formPanel) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	s := stateOf(context, p)
	if s == nil {
		return nil
	}
	f := s.currentFile()
	var errMsg string
	switch {
	case s.editor != nil && s.editor.Err != nil:
		errMsg = s.T("open.config", s.editor.Err.Error())
	case f != nil && f.Err != nil:
		errMsg = s.T("file.error", f.Err.Error())
	}
	if errMsg != "" {
		adder.AddWidget(&p.errText)
		p.errText.SetValue(errMsg)
		p.errText.SetMultiline(true)
		p.errText.SetWrapMode(basicwidget.WrapModeAnywhere)
		var style basicwidget.TextStyle
		style.SetColor(basicwidget.TextColorFromTint(context, basicwidget.DangerTintColor()))
		p.errText.SetBaseStyle(&style)
		return nil
	}
	adder.AddWidget(&p.panel)
	p.panel.SetContent(&p.content)
	p.panel.SetAutoBorder(true)
	p.panel.SetContentConstraints(basicwidget.PanelContentConstraintsFixedWidth)
	context.SetEnabled(&p.panel, s.busy == "")
	return nil
}

func (p *formPanel) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	layouter.LayoutWidget(&p.panel, widgetBounds.Bounds())
	u := basicwidget.UnitSize(context)
	b := widgetBounds.Bounds()
	b.Min = b.Min.Add(image.Pt(u/2, u/2))
	layouter.LayoutWidget(&p.errText, b)
}

// formContent is the rows of the form.
type formContent struct {
	guigui.DefaultWidget

	rows  guigui.WidgetSlice[*formRow]
	specs []rowSpec

	items []guigui.LinearLayoutItem
}

func (c *formContent) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	s := stateOf(context, c)
	if s == nil {
		return nil
	}
	f := s.currentFile()
	c.specs = c.specs[:0]
	if f != nil && f.Values != nil {
		c.specs = buildRows(f, s.lang.Code())
		// Nothing to compare with until the status is known.
		if b, ok := s.status.Committed[f.Spec.Path]; ok {
			markChanges(c.specs, f.Changes(b), func(n int) string { return s.T("form.removed", n) })
		}
	}
	c.rows.SetLen(len(c.specs))
	for _, r := range c.rows.All() {
		adder.AddWidget(r)
	}
	for i, r := range c.rows.All() {
		r.configure(context, s, f, &c.specs[i])
	}
	return nil
}

func (c *formContent) layout(context *guigui.Context) guigui.LinearLayout {
	u := basicwidget.UnitSize(context)
	c.items = slices.Delete(c.items, 0, len(c.items))
	for _, r := range c.rows.All() {
		c.items = append(c.items, guigui.LinearLayoutItem{Widget: r})
	}
	return guigui.LinearLayout{
		Direction: guigui.LayoutDirectionVertical,
		Items:     c.items,
		Gap:       u / 3,
		Padding:   guigui.Padding{Start: u / 2, Top: u / 2, End: u / 2, Bottom: u},
	}
}

func (c *formContent) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	c.layout(context).LayoutWidgets(context, widgetBounds.Bounds(), layouter)
}

func (c *formContent) Measure(context *guigui.Context, constraints guigui.Constraints) image.Point {
	return c.layout(context).Measure(context, constraints)
}

// formRow is one row of the form. Which children it has depends on its
// rowSpec, which can change from one build to the next.
type formRow struct {
	guigui.DefaultWidget

	label     basicwidget.Text
	help      basicwidget.Text
	input     guigui.WidgetWithSize[*basicwidget.TextInput]
	toggle    basicwidget.Toggle
	sel       basicwidget.Select[string]
	button    basicwidget.Button
	errorText basicwidget.Text

	spec *rowSpec
	// boundKey is what the inputs show; when the row is reused for another
	// value, the inputs are reset.
	boundKey string
	seeding  bool
	// hasError is whether errorText is shown.
	hasError bool

	labelItems []guigui.LinearLayoutItem
	items      []guigui.LinearLayoutItem
}

func (r *formRow) Build(context *guigui.Context, adder *guigui.ChildAdder) error {
	if r.spec == nil {
		return nil
	}
	adder.AddWidget(&r.label)
	switch r.spec.kind {
	case rowElement, rowAdd:
		adder.AddWidget(&r.button)
	case rowValue:
		if r.spec.help != "" {
			adder.AddWidget(&r.help)
		}
		switch r.spec.field.Type {
		case schema.Bool:
			adder.AddWidget(&r.toggle)
		case schema.Enum:
			adder.AddWidget(&r.sel)
		default:
			adder.AddWidget(&r.input)
		}
		if r.hasError {
			adder.AddWidget(&r.errorText)
		}
	}
	return nil
}

func (r *formRow) WriteStateKey(context *guigui.Context, w *guigui.StateKeyWriter) {
	w.WriteBool(r.spec != nil && r.spec.changed)
}

// Draw marks a row that is not saved yet with a color and a bar.
func (r *formRow) Draw(context *guigui.Context, widgetBounds *guigui.WidgetBounds, dst *ebiten.Image) {
	if r.spec == nil || !r.spec.changed {
		return
	}
	u := basicwidget.UnitSize(context)
	b := widgetBounds.Bounds()
	b.Min.X += max(r.spec.level*u-u/4, 0)
	tint := color.NRGBAModel.Convert(basicwidget.WarningTintColor()).(color.NRGBA)
	back := tint
	back.A = 0x38
	basicwidgetdraw.DrawRoundedRect(context, dst, b, back, u/8)
	b.Max.X = b.Min.X + u/6
	basicwidgetdraw.DrawRoundedRect(context, dst, b, tint, u/12)
}

// configure is called by formContent's Build, before r's own Build.
func (r *formRow) configure(context *guigui.Context, s *State, f *app.File, spec *rowSpec) {
	r.spec = spec
	// The same path in another file, or after the values are read again,
	// is another value.
	key := fmt.Sprint(s.loads, "\x00", f.Spec.Path, "\x00", spec.key())
	reset := r.boundKey != key
	if reset {
		r.boundKey = key
	}
	u := basicwidget.UnitSize(context)

	r.label.SetValue(spec.label)
	r.label.SetVerticalAlign(basicwidget.VerticalAlignMiddle)
	var labelStyle basicwidget.TextStyle
	if spec.kind == rowHeading || spec.kind == rowElement {
		labelStyle.SetBold(true)
	}
	if spec.kind == rowHeading {
		labelStyle.SetScale(1.15)
	}
	r.label.SetBaseStyle(&labelStyle)
	r.label.SetMultiline(spec.kind == rowValue)
	r.label.SetWrapMode(basicwidget.WrapModeNormal)

	r.hasError = false
	switch spec.kind {
	case rowElement:
		arr, index := spec.path[:len(spec.path)-1], spec.index
		r.button.SetText(s.T("form.remove"))
		r.button.SetType(basicwidget.ButtonTypeNormal)
		r.button.SetTintColor(basicwidget.DangerTintColor())
		r.button.OnDown(func(context *guigui.Context) {
			s.removeElement(f, arr, index)
		})
		return
	case rowAdd:
		p := spec.path
		r.button.SetText(s.T("form.add"))
		r.button.SetTintColor(nil)
		r.button.OnDown(func(context *guigui.Context) {
			s.addElement(f, p)
		})
		return
	case rowHeading:
		return
	}

	field, p := spec.field, spec.path
	r.help.SetValue(spec.help)
	r.help.SetMultiline(true)
	r.help.SetWrapMode(basicwidget.WrapModeNormal)
	var helpStyle basicwidget.TextStyle
	helpStyle.SetScale(0.85)
	helpStyle.SetColor(basicwidget.TextColorFromTint(context, basicwidget.InfoTintColor()))
	r.help.SetBaseStyle(&helpStyle)

	v, ok := app.Get(f.Values, p)
	problems := f.ProblemsAt(p)
	d, hasDraft := s.draft(f, p)
	var errMsg string
	switch {
	case hasDraft:
		errMsg = s.T(string(d.err))
	case len(problems) > 0:
		errMsg = s.T("problem." + problems[0].Code)
	}

	switch field.Type {
	case schema.Bool:
		b, _ := v.(bool)
		r.seeding = true
		r.toggle.SetValue(b)
		r.seeding = false
		r.toggle.OnValueChanged(func(context *guigui.Context, value bool) {
			if !r.seeding {
				s.set(f, p, value)
			}
		})
	case schema.Enum:
		items := make([]basicwidget.SelectItem[string], 0, len(field.Options)+1)
		if !field.Required {
			items = append(items, basicwidget.SelectItem[string]{Text: s.T("form.none"), Value: ""})
		}
		cur, _ := v.(string)
		found := !ok && !field.Required
		for _, o := range field.Options {
			items = append(items, basicwidget.SelectItem[string]{Text: optionLabel(field, o.Value, s.lang.Code()), Value: o.Value})
			found = found || o.Value == cur
		}
		if ok && !found {
			// Show the value of the file even when it is not an option.
			items = append(items, basicwidget.SelectItem[string]{Text: cur, Value: cur})
		}
		r.seeding = true
		r.sel.SetItems(items)
		r.sel.SelectItemByValue(cur)
		r.seeding = false
		r.sel.OnItemSelected(func(context *guigui.Context, index int) {
			if r.seeding {
				return
			}
			item, ok := r.sel.ItemByIndex(index)
			if !ok {
				return
			}
			if item.Value == "" && !field.Required {
				s.set(f, p, nil)
				return
			}
			s.set(f, p, item.Value)
		})
	default:
		ti := r.input.Widget()
		text := formatValue(field, v, ok)
		multiline := field.Type == schema.TextType || field.Type == schema.StringList
		ti.SetMultiline(multiline)
		if multiline {
			ti.SetWrapMode(basicwidget.WrapModeNormal)
			r.input.SetFixedHeight(4 * u)
		} else {
			r.input.SetIntrinsicSize()
		}
		ti.SetPlaceholder(placeholder(field, s))
		if reset {
			// A draft typed before shows again, for example when coming
			// back to this file.
			if hasDraft {
				text = d.text
			}
			r.seeding = true
			ti.ForceSetValue(text)
			r.seeding = false
		} else if !hasDraft {
			ti.SetValue(text)
		}
		ti.OnValueChanged(func(context *guigui.Context, text string, committed bool) {
			if r.seeding || !committed {
				return
			}
			value, perr := parseValue(field, text)
			s.setDraft(f, p, text, perr)
			if perr != "" {
				return
			}
			s.set(f, p, value)
		})
		ti.SetError(errMsg != "")
		ti.SetSupportText(errMsg)
		return
	}
	if errMsg != "" {
		r.hasError = true
		r.errorText.SetValue(errMsg)
		var style basicwidget.TextStyle
		style.SetScale(0.85)
		style.SetColor(basicwidget.TextColorFromTint(context, basicwidget.DangerTintColor()))
		r.errorText.SetBaseStyle(&style)
	}
}

func placeholder(f *schema.Field, s *State) string {
	if p := f.Placeholder.Get(s.lang.Code()); p != "" {
		return p
	}
	switch f.Type {
	case schema.Date:
		return s.T("placeholder.date")
	case schema.URL:
		return "https://"
	case schema.IntegerList:
		return s.T("placeholder.integer_list")
	}
	return ""
}

func (r *formRow) layout(context *guigui.Context) guigui.LinearLayout {
	u := basicwidget.UnitSize(context)
	indent := guigui.LinearLayoutItem{Size: guigui.FixedSize(r.spec.level * u)}
	r.items = slices.Delete(r.items, 0, len(r.items))
	r.labelItems = slices.Delete(r.labelItems, 0, len(r.labelItems))
	switch r.spec.kind {
	case rowHeading:
		r.items = append(r.items, indent,
			guigui.LinearLayoutItem{Widget: &r.label, Size: guigui.FlexibleSize(1)})
	case rowElement:
		r.items = append(r.items, indent,
			guigui.LinearLayoutItem{Widget: &r.label, Size: guigui.FlexibleSize(1)},
			guigui.LinearLayoutItem{Widget: &r.button})
	case rowAdd:
		r.items = append(r.items, indent,
			guigui.LinearLayoutItem{Widget: &r.button},
			guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
	default:
		r.labelItems = append(r.labelItems, guigui.LinearLayoutItem{Widget: &r.label})
		if r.spec.help != "" {
			r.labelItems = append(r.labelItems, guigui.LinearLayoutItem{Widget: &r.help})
		}
		labelColumn := guigui.LinearLayout{
			Direction: guigui.LayoutDirectionVertical,
			Items:     r.labelItems,
			Gap:       u / 8,
		}
		// Inputs line up whatever the level: the label column shrinks as
		// the indent grows.
		labelWidth := max(10*u-r.spec.level*u, 4*u)
		r.items = append(r.items, indent,
			guigui.LinearLayoutItem{Layout: &labelColumn, Size: guigui.FixedSize(labelWidth)})
		var input guigui.LinearLayoutItem
		switch r.spec.field.Type {
		case schema.Bool:
			input = guigui.LinearLayoutItem{Widget: &r.toggle}
		case schema.Enum:
			input = guigui.LinearLayoutItem{Widget: &r.sel}
		default:
			input = guigui.LinearLayoutItem{Widget: &r.input, Size: guigui.FlexibleSize(1)}
		}
		if input.Size == (guigui.Size{}) {
			// Keep small inputs at their own width, followed by the error.
			inputRow := []guigui.LinearLayoutItem{input}
			if r.hasError {
				inputRow = append(inputRow, guigui.LinearLayoutItem{Widget: &r.errorText})
			}
			inputRow = append(inputRow, guigui.LinearLayoutItem{Size: guigui.FlexibleSize(1)})
			r.items = append(r.items, guigui.LinearLayoutItem{
				Size: guigui.FlexibleSize(1),
				Layout: &guigui.LinearLayout{
					Direction: guigui.LayoutDirectionHorizontal,
					Items:     inputRow,
					Gap:       u / 2,
				},
			})
		} else {
			// Keep the input at its own height when the label column is
			// taller, with a help text.
			r.items = append(r.items, guigui.LinearLayoutItem{
				Size: guigui.FlexibleSize(1),
				Layout: &guigui.LinearLayout{
					Direction: guigui.LayoutDirectionVertical,
					Items:     []guigui.LinearLayoutItem{{Widget: &r.input}, {Size: guigui.FlexibleSize(1)}},
				},
			})
		}
	}
	return guigui.LinearLayout{
		Direction: guigui.LayoutDirectionHorizontal,
		Items:     r.items,
		Gap:       u / 2,
	}
}

func (r *formRow) Layout(context *guigui.Context, widgetBounds *guigui.WidgetBounds, layouter *guigui.ChildLayouter) {
	if r.spec == nil {
		return
	}
	r.layout(context).LayoutWidgets(context, widgetBounds.Bounds(), layouter)
}

func (r *formRow) Measure(context *guigui.Context, constraints guigui.Constraints) image.Point {
	if r.spec == nil {
		return image.Point{}
	}
	return r.layout(context).Measure(context, constraints)
}
