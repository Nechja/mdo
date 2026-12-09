package themestudio

import (
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

type roleScreen struct {
	e        *editor
	role     theme.Role
	fields   *fieldList
	buttons  widget.Buttons
	onButton bool
}

var underlineChoices = []string{"", "none", "single", "double", "curly", "dotted", "dashed"}

func newRoleScreen(e *editor, r theme.Role) *roleScreen {
	rs := &roleScreen{e: e, role: r}
	rs.fields = newFieldList(func() { rs.onButton = false },
		rs.colourField("Foreground", func(o *theme.RoleOverride) *string { return &o.FG }, func(st theme.Style) theme.Color { return st.FG }),
		rs.colourField("Background", func(o *theme.RoleOverride) *string { return &o.BG }, func(st theme.Style) theme.Color { return st.BG }),
		rs.flagField("Bold", func(o *theme.RoleOverride) **bool { return &o.Bold }, func(st theme.Style) bool { return st.Bold }),
		rs.flagField("Italic", func(o *theme.RoleOverride) **bool { return &o.Italic }, func(st theme.Style) bool { return st.Italic }),
		rs.underlineField(),
		rs.colourField("Underline colour", func(o *theme.RoleOverride) *string { return &o.UnderlineColor }, func(st theme.Style) theme.Color { return st.UnderlineColor }),
		rs.flagField("Strikethrough", func(o *theme.RoleOverride) **bool { return &o.Strike }, func(st theme.Style) bool { return st.Strike }),
		rs.flagField("Faint", func(o *theme.RoleOverride) **bool { return &o.Faint }, func(st theme.Style) bool { return st.Faint }),
	)
	rs.buttons.Items = []plugin.Button{{Label: "Reset to derived"}, {Label: "Done", Default: true}}
	rs.buttons.SetFocused(1)
	rs.buttons.OnPress = func(i int) {
		rs.onButton = true
		if i == 0 {
			e.setOverride(r, theme.RoleOverride{})
			return
		}
		rs.back()
	}
	return rs
}

func (rs *roleScreen) style() theme.Style {
	if rs.e.resolved == nil {
		return theme.Style{}
	}
	return rs.e.resolved.Style(rs.role)
}

func (rs *roleScreen) change(mutate func(o *theme.RoleOverride)) {
	o := rs.e.override(rs.role)
	mutate(&o)
	rs.e.setOverride(rs.role, o)
}

func (rs *roleScreen) colourField(label string, slot func(o *theme.RoleOverride) *string, resolved func(theme.Style) theme.Color) field {
	current := func() string {
		o := rs.e.override(rs.role)
		return *slot(&o)
	}
	set := func(value string) { rs.change(func(o *theme.RoleOverride) { *slot(o) = value }) }
	return field{
		label: label,
		value: func() string {
			colour := resolved(rs.style())
			switch {
			case current() != "":
				return strings.ToUpper(current())
			case colour.IsSet():
				return "derived " + colour.Hex()
			}
			return "derived, none"
		},
		swatch: func() (theme.Color, bool) {
			colour := resolved(rs.style())
			return colour, colour.IsSet()
		},
		marked: func() bool { return current() != "" },
		reset:  func() { set("") },
		enter: func() {
			before := current()
			initial := resolved(rs.style())
			if !initial.IsSet() && rs.e.resolved != nil {
				initial = rs.e.resolved.Style(theme.Text).FG
			}
			rs.e.s.push(newColourPicker(rs.e.s, rs.role.String()+" "+strings.ToLower(label), initial,
				func(c theme.Color) { set(c.Hex()) },
				func(commit bool) {
					if !commit {
						set(before)
					}
					rs.e.s.pop()
				}))
		},
	}
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (rs *roleScreen) flagField(label string, slot func(o *theme.RoleOverride) **bool, resolved func(theme.Style) bool) field {
	current := func() *bool {
		o := rs.e.override(rs.role)
		return *slot(&o)
	}
	return field{
		label: label,
		value: func() string {
			if v := current(); v != nil {
				return onOff(*v)
			}
			return "derived, " + onOff(resolved(rs.style()))
		},
		marked: func() bool { return current() != nil },
		reset:  func() { rs.change(func(o *theme.RoleOverride) { *slot(o) = nil }) },
		cycle: func(int) {
			next := !resolved(rs.style())
			rs.change(func(o *theme.RoleOverride) { *slot(o) = &next })
		},
	}
}

func (rs *roleScreen) underlineField() field {
	current := func() string { return rs.e.override(rs.role).Underline }
	return field{
		label: "Underline",
		value: func() string {
			if current() != "" {
				return current()
			}
			return "derived, " + rs.style().Underline.String()
		},
		marked: func() bool { return current() != "" },
		reset:  func() { rs.change(func(o *theme.RoleOverride) { o.Underline = "" }) },
		cycle: func(direction int) {
			at := 0
			for i, choice := range underlineChoices {
				if choice == current() {
					at = i
				}
			}
			next := underlineChoices[(at+direction+len(underlineChoices))%len(underlineChoices)]
			rs.change(func(o *theme.RoleOverride) { o.Underline = next })
		},
	}
}

func (rs *roleScreen) back() { rs.e.s.pop() }

func (rs *roleScreen) paste(string) bool { return false }

func (rs *roleScreen) hint() []string {
	return []string{"Enter or Space change", "Left/Right cycle", "Del back to derived", "Esc done"}
}

func (rs *roleScreen) key(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "tab", "shift+tab":
		rs.onButton = !rs.onButton
		return true
	}
	if rs.onButton {
		switch ev.Key {
		case "left", "right", "enter", "space":
			return rs.buttons.HandleKey(ev)
		case "up":
			rs.onButton = false
			return true
		}
		return false
	}
	if ev.Key == "down" && rs.fields.box.current() == len(rs.fields.fields)-1 {
		rs.onButton = true
		return true
	}
	return rs.fields.key(ev)
}

func (rs *roleScreen) draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	title := c.StyleOn(theme.DialogTitle, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	used := c.TextTruncated(1, 0, w-2, rs.role.String(), title)
	c.TextTruncated(2+used, 0, w-3-used, roleGroup(rs.role)+" role", muted)
	if rs.e.resolved != nil {
		sample := " The quick brown fox "
		c.TextTruncated(1, 1, w-2, sample, roleSample(rs.e.resolved, rs.role))
	}
	statusH := rs.e.statusHeight(h)
	rs.fields.draw(c.Sub(draw.Rect{Y: 3, W: w, H: h - 5 - statusH}), focused && !rs.onButton)
	rs.e.drawStatus(c, h-2-statusH, statusH)
	rs.buttons.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused && rs.onButton)
}
