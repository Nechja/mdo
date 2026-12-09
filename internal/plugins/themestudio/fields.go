package themestudio

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type field struct {
	label  string
	value  func() string
	swatch func() (theme.Color, bool)
	marked func() bool
	enter  func()
	cycle  func(direction int)
	reset  func()
}

type fieldList struct {
	fields []field
	box    listBox
}

func newFieldList(onFocus func(), fields ...field) *fieldList {
	f := &fieldList{fields: fields}
	f.box.count = func() int { return len(f.fields) }
	f.box.onFocus = onFocus
	f.box.onAccept = f.activate
	f.box.oneClick = true
	return f
}

func (f *fieldList) hasSwatches() bool {
	for _, current := range f.fields {
		if current.swatch != nil {
			return true
		}
	}
	return false
}

func (f *fieldList) activate(i int) {
	switch field := f.fields[i]; {
	case field.enter != nil:
		field.enter()
	case field.cycle != nil:
		field.cycle(1)
	}
}

func (f *fieldList) selected() (field, bool) {
	i := f.box.current()
	if i < 0 {
		return field{}, false
	}
	return f.fields[i], true
}

func (f *fieldList) key(e plugin.KeyEvent) bool {
	current, ok := f.selected()
	if !ok {
		return false
	}
	switch e.Key {
	case "left":
		if current.cycle == nil {
			return false
		}
		current.cycle(-1)
	case "right":
		if current.cycle == nil {
			return false
		}
		current.cycle(1)
	case "space":
		f.activate(f.box.selected)
	case "delete", "backspace":
		if current.reset == nil || current.marked == nil || !current.marked() {
			return false
		}
		current.reset()
	default:
		return f.box.key(e)
	}
	return true
}

const fieldLabelWidth = 18

func (f *fieldList) draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Dialog)
	f.box.draw(c, func(c draw.Canvas, y, index int, selected bool) {
		current := f.fields[index]
		w := c.Width()
		st := c.StyleOn(theme.Text, theme.Dialog)
		muted := c.StyleOn(theme.TextMuted, theme.Dialog)
		if selected && focused {
			st = c.Style(theme.PickerItemSelected)
			muted = st
			c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
		} else if selected {
			st = st.With(draw.Bold)
		}
		c.TextTruncated(1, y, fieldLabelWidth-1, current.label, muted)
		x := fieldLabelWidth
		if current.swatch != nil {
			if colour, ok := current.swatch(); ok {
				c.Fill(draw.Rect{X: x, Y: y, W: 2, H: 1}, draw.Style{BG: draw.FromThemeColor(colour)})
			}
		}
		if f.hasSwatches() {
			x += 3
		}
		marked := current.marked != nil && current.marked()
		right := w - 1
		if marked {
			right -= 2
		}
		c.TextTruncated(x, y, right-x, current.value(), st)
		if !marked {
			return
		}
		mark := surface
		mark.FG = c.Style(theme.TabModified).FG
		if selected && focused {
			mark = st
		}
		c.Text(w-2, y, c.Icon(icons.Dirty), mark)
		if current.reset != nil {
			c.OnMouse(draw.Rect{X: w - 3, Y: y, W: 3, H: 1}, func(e draw.MouseEvent) {
				if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
					f.box.setSelected(index)
					current.reset()
				}
			})
		}
	})
}
