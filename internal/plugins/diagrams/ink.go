package diagrams

import (
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/render"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

type inkRoles struct {
	role  theme.Role
	attr  draw.Attr
	plain bool
}

var inkTable = map[render.Ink]inkRoles{
	render.InkBorder:     {role: theme.CodeFunction},
	render.InkText:       {role: theme.Text},
	render.InkEdge:       {role: theme.TextMuted},
	render.InkArrow:      {role: theme.CodeOperator, attr: draw.Bold},
	render.InkEdgeText:   {role: theme.CodeString},
	render.InkFrame:      {role: theme.Border},
	render.InkFrameTitle: {role: theme.MDHeading3, attr: draw.Bold},
	render.InkNoteBorder: {role: theme.MDCallout},
	render.InkNoteText:   {role: theme.MDCallout},
	render.InkLifeline:   {role: theme.IndentGuide},
	render.InkActivation: {role: theme.MDHighlight},
	render.InkTitle:      {role: theme.MDHeading1, attr: draw.Bold},
	render.InkMuted:      {role: theme.TextMuted},
	render.InkWedge:      {role: theme.Text},
}

type palette struct {
	th         *theme.Theme
	surface    theme.Role
	monochrome bool
	base       draw.Style
	roles      map[render.Ink]draw.Style
	custom     map[string]draw.Color
}

func newPalette(th *theme.Theme, surface theme.Role, monochrome bool) *palette {
	p := &palette{th: th, surface: surface, monochrome: monochrome, roles: map[render.Ink]draw.Style{}, custom: map[string]draw.Color{}}
	p.base = draw.FromTheme(th.Style(surface))
	for ink, r := range inkTable {
		st := draw.FromTheme(th.On(r.role, surface)).With(r.attr)
		if ink == render.InkEdgeText {
			st = st.With(draw.Italic)
		}
		p.roles[ink] = st
	}
	return p
}

func (p *palette) accentFor(hex string) (int, bool) {
	c, err := theme.Hex(hex)
	if err != nil {
		return 0, false
	}
	accents := p.th.Accents()
	if len(accents) == 0 {
		return 0, false
	}
	best, bestDistance := 0, -1.0
	for i, a := range accents {
		if d := theme.Distance(a, c); bestDistance < 0 || d < bestDistance {
			best, bestDistance = i, d
		}
	}
	return best, true
}

func (p *palette) fillColour(hex string) (draw.Color, bool) {
	if hex == "" || p.monochrome {
		return draw.Color{}, false
	}
	key := "fill" + hex
	if c, ok := p.custom[key]; ok {
		return c, c.Set
	}
	i, ok := p.accentFor(hex)
	c := draw.Color{}
	if ok {
		c = draw.FromThemeColor(p.th.FaintAccent(i))
	}
	p.custom[key] = c
	return c, c.Set
}

func (p *palette) strokeColour(hex string) (draw.Color, bool) {
	if hex == "" || p.monochrome {
		return draw.Color{}, false
	}
	key := "stroke" + hex
	if c, ok := p.custom[key]; ok {
		return c, c.Set
	}
	i, ok := p.accentFor(hex)
	c := draw.Color{}
	if ok {
		bg := p.th.Style(p.surface).BG
		c = draw.FromThemeColor(p.th.Accent(i).WithContrast(p.th.MinContrast(theme.TierBody), bg))
	}
	p.custom[key] = c
	return c, c.Set
}

func (p *palette) textOn(bg draw.Color) draw.Color {
	base := p.th.Style(theme.Text).FG
	target := theme.RGB(bg.R, bg.G, bg.B)
	return draw.FromThemeColor(base.WithContrast(p.th.MinContrast(theme.TierBody), target))
}

func (p *palette) wedgeColour(i int) draw.Color {
	accents := p.th.Accents()
	if len(accents) == 0 || p.monochrome {
		return p.roles[render.InkText].FG
	}
	return draw.FromThemeColor(accents[i%len(accents)])
}

func (p *palette) style(cell render.Cell) draw.Style {
	st, ok := p.roles[cell.Ink]
	if !ok {
		st = p.base
	}
	if cell.Ink == render.InkWedge {
		st = st.WithFG(p.wedgeColour(cell.Wedge))
	}
	if p.monochrome {
		return st
	}
	return p.classColours(cell.Style, cell, st)
}

func (p *palette) classColours(s graph.Style, cell render.Cell, st draw.Style) draw.Style {
	switch cell.Ink {
	case render.InkBorder, render.InkNoteBorder:
		if c, ok := p.strokeColour(s.Stroke); ok {
			st = st.WithFG(c)
		}
	case render.InkText, render.InkNoteText:
		if c, ok := p.strokeColour(s.Color); ok {
			st = st.WithFG(c)
		}
	}
	if !cell.Filled {
		return st
	}
	if c, ok := p.fillColour(s.Fill); ok {
		st = st.WithBG(c)
		if cell.Ink == render.InkText && s.Color == "" {
			st = st.WithFG(p.textOn(c))
		}
	}
	return st
}
