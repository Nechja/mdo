package theme

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

type Definition struct {
	ID   string `toml:"id"`
	Name string `toml:"name,omitempty"`

	Base string `toml:"base,omitempty"`

	Collection string `toml:"collection,omitempty"`

	Dark *bool `toml:"dark,omitempty"`

	Stripes []string `toml:"stripes,omitempty"`
	Tint    string   `toml:"tint,omitempty"`

	Roles map[string]RoleOverride `toml:"roles,omitempty"`
}

type RoleOverride struct {
	FG             string `toml:"fg,omitempty"`
	BG             string `toml:"bg,omitempty"`
	UnderlineColor string `toml:"underline_color,omitempty"`
	Underline      string `toml:"underline,omitempty"`
	Bold           *bool  `toml:"bold,omitempty"`
	Italic         *bool  `toml:"italic,omitempty"`
	Strike         *bool  `toml:"strike,omitempty"`
	Faint          *bool  `toml:"faint,omitempty"`
}

func (t *Theme) Derive(def Definition) (*Theme, error) {
	var errs []error
	id := NormalizeID(def.ID)
	if id == "" {
		errs = append(errs, errors.New("theme has no id"))
	}
	fail := func(format string, args ...any) {
		errs = append(errs, fmt.Errorf("theme %q: "+format, append([]any{def.ID}, args...)...))
	}

	stripes, tint := parseStripesAndTint(def, fail)
	dark := t.Dark
	if def.Dark != nil {
		dark = *def.Dark
	}

	out := t.buildDerivedBase(dark, stripes, tint)
	applyDerivedMeta(out, id, def)
	unknown := applyRoleOverrides(out, def.Roles, fail)
	for _, n := range unknown {
		hint := ""
		if s := suggestRole(n); s != "" {
			hint = fmt.Sprintf(" (did you mean %q?)", s)
		}
		fail("unknown role %q%s", n, hint)
	}
	if len(unknown) > 0 {
		errs = append(errs, fmt.Errorf("valid roles: %s", strings.Join(roleNames[:], ", ")))
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	out.enforce()
	return out, nil
}

func parseStripesAndTint(def Definition, fail func(string, ...any)) ([]Color, Color) {
	var stripes []Color
	for _, h := range def.Stripes {
		c, err := Hex(h)
		if err != nil {
			fail("stripes: %v", err)
			continue
		}
		stripes = append(stripes, c)
	}
	var tint Color
	if strings.TrimSpace(def.Tint) != "" {
		c, err := Hex(def.Tint)
		if err != nil {
			fail("tint: %v", err)
		}
		tint = c
	}
	return stripes, tint
}

func (t *Theme) buildDerivedBase(dark bool, stripes []Color, tint Color) *Theme {
	switch {
	case len(stripes) > 0:
		return Build(Spec{Dark: dark, HighContrast: t.HighContrast, Stripes: stripes, Tint: tint})
	case dark != t.Dark || tint.IsSet():
		spec := t.spec
		spec.Dark = dark
		if dark != t.Dark {
			spec.HighContrast = false
			spec.Background, spec.Foreground, spec.Seeds, spec.Paint = Color{}, Color{}, nil, nil
		}
		if tint.IsSet() {
			spec.Tint = tint
		}
		return Build(spec)
	default:
		return t.clone()
	}
}

func applyDerivedMeta(out *Theme, id string, def Definition) {
	out.ID, out.Family = id, id
	out.spec.ID, out.spec.Family = id, id
	out.Name = strings.TrimSpace(def.Name)
	if out.Name == "" {
		out.Name = titleFromID(id)
	}
	out.spec.Name = out.Name
	out.Collection = strings.TrimSpace(def.Collection)
	if out.Collection == "" {
		out.Collection = CollectionMine
	}
	out.spec.Collection = out.Collection
}

func applyRoleOverrides(out *Theme, roles map[string]RoleOverride, fail func(string, ...any)) []string {
	names := make([]string, 0, len(roles))
	for n := range roles {
		names = append(names, n)
	}
	sort.Strings(names)
	var unknown []string
	for _, n := range names {
		r, ok := RoleByName(n)
		if !ok {
			unknown = append(unknown, n)
			continue
		}
		applyRoleOverride(out, r, n, roles[n], fail)
	}
	return unknown
}

func applyRoleOverride(out *Theme, r Role, name string, o RoleOverride, fail func(string, ...any)) {
	s := &out.styles[r]
	pinFG := applyOverrideColor(name, "fg", o.FG, &s.FG, fail)
	applyOverrideColor(name, "bg", o.BG, &s.BG, fail)
	pinUL := applyOverrideColor(name, "underline_color", o.UnderlineColor, &s.UnderlineColor, fail)
	if pinFG || pinUL {
		out.pinned[r] = true
	}
	if u := strings.ToLower(strings.TrimSpace(o.Underline)); u != "" {
		if style, ok := parseUnderlineStyle(u); ok {
			s.Underline = style
		} else {
			fail("role %q underline: unknown style %q (valid: %s)", name, o.Underline, strings.Join(underlineNames, ", "))
		}
	}
	for _, f := range []struct {
		src *bool
		dst *bool
	}{{o.Bold, &s.Bold}, {o.Italic, &s.Italic}, {o.Strike, &s.Strike}, {o.Faint, &s.Faint}} {
		if f.src != nil {
			*f.dst = *f.src
		}
	}
}

func applyOverrideColor(roleName, field, raw string, dst *Color, fail func(string, ...any)) bool {
	v := strings.TrimSpace(raw)
	if v == "" {
		return false
	}
	if strings.EqualFold(v, "none") {
		*dst = Color{}
		return true
	}
	c, err := Hex(v)
	if err != nil {
		fail("role %q %s: %v", roleName, field, err)
		return false
	}
	*dst = c
	return true
}

func parseUnderlineStyle(u string) (UnderlineStyle, bool) {
	for i, un := range underlineNames {
		if u == un {
			return UnderlineStyle(i), true
		}
	}
	return UnderlineNone, false
}

func titleFromID(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}
