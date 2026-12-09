package images

import (
	"fmt"
	"image/color"
	"path/filepath"

	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	maxPreviewRows   = 20
	placeholderWidth = 48
	placeholderRows  = 4
)

type previewKey struct {
	version uint64
	epoch   uint64
	icons   string
	theme   string
	plain   bool
}

type docPreview struct {
	key    previewKey
	refs   map[int]*ref
	places map[int]*placement
}

type placement struct {
	deco plugin.LineDecorations
	load *load
}

func (p *Plugin) previewKey(d plugin.Document) previewKey {
	return previewKey{
		version: d.Buffer().Version(), epoch: p.epoch,
		icons: p.h.Icons().Kind(), theme: p.h.Theme().ID, plain: p.colourless(),
	}
}

func (p *Plugin) cacheFor(d plugin.Document) *docPreview {
	key := p.previewKey(d)
	c := p.preview[d.ID()]
	if c == nil || c.key != key {
		c = &docPreview{key: key, refs: map[int]*ref{}, places: map[int]*placement{}}
		p.preview[d.ID()] = c
	}
	return c
}

func (c *docPreview) refAt(d plugin.Document, md *markdown.Cache, line int) *ref {
	if r, ok := c.refs[line]; ok {
		return r
	}
	r := lineRef(md, line, d.Buffer().Line(line))
	c.refs[line] = r
	return r
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	md := d.Markdown()
	if md == nil || !md.IsMarkdown() || line < 0 || line >= d.Buffer().LineCount() {
		return plugin.LineDecorations{}
	}
	c := p.cacheFor(d)
	r := c.refAt(d, md, line)
	if r == nil {
		return plugin.LineDecorations{}
	}
	pl := c.places[line]
	if pl == nil {
		l := p.imageFor(p.noteDir(d), *r)
		pl = &placement{deco: p.layout(*r, l), load: l}
		c.places[line] = pl
	}
	pl.load.seen = p.generation
	if len(pl.deco.EndOfLine) > 0 && d.Buffer().Cursor().Line == line {
		return plugin.LineDecorations{}
	}
	return pl.deco
}

func (p *Plugin) imageAt(d plugin.Document, line int) (*load, bool) {
	md := d.Markdown()
	if md == nil || !md.IsMarkdown() || line < 0 || line >= d.Buffer().LineCount() {
		return nil, false
	}
	r := p.cacheFor(d).refAt(d, md, line)
	if r == nil {
		return nil, false
	}
	l := p.imageFor(p.noteDir(d), *r)
	return l, l.done && l.err == nil
}

func (p *Plugin) layout(r ref, l *load) plugin.LineDecorations {
	switch {
	case !l.done:
		return plugin.LineDecorations{}
	case l.err != nil:
		text := imagecell.Label(r.alt) + " " + problem(r, l.err)
		return plugin.LineDecorations{EndOfLine: []plugin.Annotation{{Text: text, Style: p.ink(theme.GutterWarning)}}}
	case p.ascii() || p.colourless():
		return plugin.LineDecorations{Blocks: []plugin.Block{p.placeholderBlock(r.alt, p.describe(l))}}
	}
	return plugin.LineDecorations{Blocks: []plugin.Block{p.pictureBlock(r, l)}}
}

func pictureColumns(width, percent int) int {
	if percent <= 0 || percent > 100 {
		percent = 100
	}
	return max(1, width*percent/100)
}

func (p *Plugin) pictureBlock(r ref, l *load) plugin.Block {
	cells := &cellCache{}
	return plugin.Block{
		Rows: func(width int) int {
			_, h := imagecell.Fit(l.picture.w, l.picture.h, pictureColumns(width, r.percent), maxPreviewRows)
			return h
		},
		Draw: func(c draw.Canvas, firstRow int) {
			im := p.imageOf(l)
			if im == nil {
				return
			}
			w, _ := c.Size()
			if caps := p.h.Graphics(); caps.Kitty || caps.Sixel {
				p.drawGraphic(c, im, pictureColumns(w, r.percent), firstRow, caps)
				return
			}
			rows := cells.get(im, pictureColumns(w, r.percent), maxPreviewRows, p.background())
			for y := firstRow; y < len(rows); y++ {
				for x, cell := range rows[y] {
					c.Set(x, y-firstRow, cell.Text, 1, cellStyle(cell))
				}
			}
		},
		Mouse: func(e plugin.MouseEvent, row int) bool {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft && e.Clicks == 2 {
				p.viewLoad(l)
				return true
			}
			return false
		},
	}
}

const (
	defaultCellWidth  = 10
	defaultCellHeight = 20
	maxCachedPNGs     = 32
)

func (p *Plugin) drawGraphic(c draw.Canvas, im *imagecell.Image, cols, firstRow int, caps plugin.GraphicsCaps) {
	w, h := im.Fit(cols, maxPreviewRows)
	if w == 0 {
		return
	}
	cw, ch := caps.CellWidth, caps.CellHeight
	if cw <= 0 {
		cw = defaultCellWidth
	}
	if ch <= 0 {
		ch = defaultCellHeight
	}
	pw, ph, bg := w*cw, h*ch, p.background()
	id := im.ID(pw, ph, bg)
	c.Graphic(draw.Rect{Y: -firstRow, W: w, H: h}, id, func() []byte { return p.png(id, im, pw, ph, bg) })
}

func (p *Plugin) png(id uint32, im *imagecell.Image, pw, ph int, bg color.RGBA) []byte {
	if data, ok := p.pngs[id]; ok {
		return data
	}
	data := im.PNG(pw, ph, bg)
	if len(p.pngs) >= maxCachedPNGs || p.pngBytes+len(data) > maxCachedBytes {
		clear(p.pngs)
		p.pngBytes = 0
	}
	p.pngs[id] = data
	p.pngBytes += len(data)
	return data
}

type cellCache struct {
	image      *imagecell.Image
	cols, rows int
	bg         color.RGBA
	cells      [][]imagecell.Cell
}

func (c *cellCache) get(im *imagecell.Image, cols, rows int, bg color.RGBA) [][]imagecell.Cell {
	if c.cells == nil || c.image != im || c.cols != cols || c.rows != rows || c.bg != bg {
		c.image, c.cols, c.rows, c.bg = im, cols, rows, bg
		c.cells = im.Cells(cols, rows, imagecell.ModeTrueColor, bg)
	}
	return c.cells
}

func cellStyle(cell imagecell.Cell) draw.Style {
	st := draw.Style{}
	if cell.HasFG {
		st.FG = rgb(cell.FG)
	}
	if cell.HasBG {
		st.BG = rgb(cell.BG)
	}
	return st
}

func (p *Plugin) placeholderBlock(alt, detail string) plugin.Block {
	ascii := p.ascii()
	ink := *p.ink(theme.TextMuted)
	return plugin.Block{
		Rows: func(width int) int {
			return len(imagecell.Placeholder(alt, detail, min(placeholderWidth, width), placeholderRows, ascii))
		},
		Draw: func(c draw.Canvas, firstRow int) {
			w, _ := c.Size()
			rows := imagecell.Placeholder(alt, detail, min(placeholderWidth, w), placeholderRows, ascii)
			for y := firstRow; y < len(rows); y++ {
				c.Text(0, y-firstRow, imagecell.Text(rows[y]), ink)
			}
		},
	}
}

func (p *Plugin) background() color.RGBA {
	r, g, b := p.h.Theme().Style(theme.EditorBG).BG.RGB8()
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

func rgb(c color.RGBA) draw.Color { return draw.RGB(c.R, c.G, c.B) }

func (p *Plugin) ink(role theme.Role) *draw.Style {
	return &draw.Style{FG: p.h.Style(role).FG}
}

func (p *Plugin) dot() string {
	if p.ascii() {
		return "-"
	}
	return "·"
}

func (p *Plugin) describe(l *load) string {
	return filepath.Base(l.path) + " " + p.dimensions(l.picture)
}

func (p *Plugin) dimensions(pic picture) string {
	times := "×"
	if p.ascii() {
		times = "x"
	}
	return fmt.Sprintf("%d%s%d %s", pic.srcW, times, pic.srcH, pic.format)
}

func problem(r ref, err error) string {
	if missing(err) {
		return "not found: " + r.target
	}
	return r.target + ": " + err.Error()
}
