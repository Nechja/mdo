package images

import (
	"fmt"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"

	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	maxPreviewRows    = 40
	maxPreviewCols    = 100
	minPreviewCols    = 8
	minPreviewRows    = 3
	previewGap        = 2
	minGutterDigits   = 3
	placeholderWidth  = 48
	sideDockMinScreen = 64
	minEditorWidth    = 24
)

type previewKey struct {
	version uint64
	epoch   uint64
	width   int
	editor  int
	icons   string
	theme   string
	plain   bool
	tab     int
}

type docPreview struct {
	key    previewKey
	refs   map[int]*ref
	places map[int]*placement
}

type placement struct {
	rows    [][]plugin.Annotation
	problem bool
	load    *load
}

func (p *Plugin) previewKey(d plugin.Document) previewKey {
	width, _ := p.h.ScreenSize()
	return previewKey{
		version: d.Buffer().Version(), epoch: p.epoch, width: width, editor: p.editorWidth(),
		icons: p.h.Icons().Kind(), theme: p.h.Theme().ID, plain: p.colourless(), tab: p.h.Settings().Editor.TabWidth,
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
	for k := 0; k < maxPreviewRows && line-k >= 0; k++ {
		at := line - k
		r := c.refAt(d, md, at)
		if r == nil {
			continue
		}
		pl := c.places[at]
		if pl == nil {
			pl = p.place(d, md, c, at, *r)
			c.places[at] = pl
		}
		if pl.load != nil {
			pl.load.seen = p.generation
		}
		if k < len(pl.rows) && !(pl.problem && d.Buffer().Cursor().Line == at) {
			return plugin.LineDecorations{EndOfLine: pl.rows[k]}
		}
		break
	}
	return plugin.LineDecorations{}
}

func (p *Plugin) imageAt(d plugin.Document, line int) (*load, bool) {
	md := d.Markdown()
	if md == nil || !md.IsMarkdown() || line < 0 || line >= d.Buffer().LineCount() {
		return nil, false
	}
	c := p.cacheFor(d)
	for k := 0; k < maxPreviewRows && line-k >= 0; k++ {
		r := c.refAt(d, md, line-k)
		if r == nil {
			continue
		}
		if k > 0 {
			if pl := c.places[line-k]; pl == nil || k >= len(pl.rows) {
				return nil, false
			}
		}
		l := p.imageFor(p.noteDir(d), *r)
		return l, l.done && l.err == nil
	}
	return nil, false
}

func (p *Plugin) editorWidth() int {
	screen, _ := p.h.ScreenSize()
	s := p.h.Settings()
	if p.h.ZenMode() {
		w := s.UI.ZenWidth
		if w == 0 {
			w = min(max(screen*3/4, 80), 140)
		}
		return min(w, screen)
	}
	if s.Sidebar.Visible && screen >= sideDockMinScreen {
		screen -= min(s.Sidebar.Width, screen-minEditorWidth)
	}
	return screen
}

func (p *Plugin) textWidth(d plugin.Document) int {
	digits := max(len(strconv.Itoa(d.Buffer().LineCount())), minGutterDigits)
	return p.editorWidth() - 1 - (digits + 2)
}

func (p *Plugin) lineWidth(text string) int {
	if strings.Contains(text, "\t") {
		text = strings.ReplaceAll(text, "\t", strings.Repeat(" ", max(1, p.h.Settings().Editor.TabWidth)))
	}
	return draw.TextWidth(text)
}

func (p *Plugin) run(d plugin.Document, md *markdown.Cache, c *docPreview, at, limit, need int) (widths []int) {
	b := d.Buffer()
	for line := at; line < b.LineCount() && len(widths) < maxPreviewRows; line++ {
		if line > at && (c.refAt(d, md, line) != nil || structural(md, line)) {
			break
		}
		w := p.lineWidth(b.Line(line))
		if w+previewGap+need > limit {
			break
		}
		widths = append(widths, w)
	}
	return widths
}

func column(widths []int) int {
	col := 0
	for _, w := range widths {
		col = max(col, w)
	}
	return col + previewGap
}

func (p *Plugin) place(d plugin.Document, md *markdown.Cache, c *docPreview, at int, r ref) *placement {
	l := p.imageFor(p.noteDir(d), r)
	pl := p.layout(d, md, c, at, r, l)
	pl.load = l
	return pl
}

func (p *Plugin) layout(d plugin.Document, md *markdown.Cache, c *docPreview, at int, r ref, l *load) *placement {
	if !l.done {
		return &placement{}
	}
	limit := p.textWidth(d)
	if l.err != nil {
		text := imagecell.Label(r.alt) + " " + problem(r, l.err)
		return &placement{rows: [][]plugin.Annotation{{{Text: text, Style: p.ink(theme.GutterWarning)}}}, problem: true}
	}
	if p.ascii() || p.colourless() {
		return p.placeholder(d, md, c, at, limit, r.alt, p.describe(l), theme.TextMuted)
	}
	widths := p.run(d, md, c, at, limit, minPreviewCols)
	if len(widths) < minPreviewRows {
		return p.compact(l)
	}
	cols := min(maxPreviewCols, limit-column(widths))
	_, h := l.image.Fit(cols, len(widths))
	widths = widths[:h]
	col := column(widths)
	cols = min(maxPreviewCols, limit-col)
	cells := l.image.Cells(cols, h, imagecell.ModeTrueColor, p.background())
	pl := &placement{rows: make([][]plugin.Annotation, len(cells))}
	for i, row := range cells {
		pl.rows[i] = append([]plugin.Annotation{pad(col - widths[i])}, runs(row)...)
	}
	return pl
}

func pad(n int) plugin.Annotation {
	return plugin.Annotation{Text: strings.Repeat(" ", max(0, n)), Style: &draw.Style{}, Joined: true}
}

func (p *Plugin) background() color.RGBA {
	r, g, b := p.h.Theme().Style(theme.EditorBG).BG.RGB8()
	return color.RGBA{R: r, G: g, B: b, A: 255}
}

func rgb(c color.RGBA) draw.Color { return draw.RGB(c.R, c.G, c.B) }

func runs(row []imagecell.Cell) []plugin.Annotation {
	var out []plugin.Annotation
	var last draw.Style
	for _, cell := range row {
		if cell.Text == "" {
			continue
		}
		st := draw.Style{}
		if cell.HasFG {
			st.FG = rgb(cell.FG)
		}
		if cell.HasBG {
			st.BG = rgb(cell.BG)
		}
		if len(out) > 0 && st == last {
			out[len(out)-1].Text += cell.Text
			continue
		}
		style := st
		out = append(out, plugin.Annotation{Text: cell.Text, Style: &style, Joined: true})
		last = st
	}
	return out
}

func (p *Plugin) placeholder(d plugin.Document, md *markdown.Cache, c *docPreview, at, limit int, alt, detail string, role theme.Role) *placement {
	need := min(placeholderWidth, max(len(imagecell.Label(alt)), len(detail))+4)
	widths := p.run(d, md, c, at, limit, need)
	if len(widths) < minPreviewRows {
		text := imagecell.Label(alt)
		if detail != "" {
			text += " " + detail
		}
		return &placement{rows: [][]plugin.Annotation{{{Text: text, Style: p.ink(role)}}}}
	}
	col := column(widths[:min(len(widths), 4)])
	cells := imagecell.Placeholder(alt, detail, min(placeholderWidth, limit-col), min(4, len(widths)), p.ascii())
	pl := &placement{rows: make([][]plugin.Annotation, len(cells))}
	for i, row := range cells {
		pl.rows[i] = []plugin.Annotation{pad(col - widths[i]), {Text: imagecell.Text(row), Style: p.ink(role), Joined: true}}
	}
	return pl
}

func (p *Plugin) ink(role theme.Role) *draw.Style {
	return &draw.Style{FG: p.h.Style(role).FG}
}

func (p *Plugin) compact(l *load) *placement {
	text := p.h.Icons().Glyph(icons.Image) + " " + p.describe(l)
	if keys := p.h.CommandKeys(viewCommand); keys != "" {
		text += " " + p.dot() + " " + keys + " to view"
	}
	return &placement{rows: [][]plugin.Annotation{{{Text: text, Role: theme.TextMuted}}}}
}

func (p *Plugin) dot() string {
	if p.ascii() {
		return "-"
	}
	return "·"
}

func (p *Plugin) describe(l *load) string {
	return filepath.Base(l.path) + " " + p.dimensions(l.image)
}

func (p *Plugin) dimensions(im *imagecell.Image) string {
	w, h := im.SourceSize()
	times := "×"
	if p.ascii() {
		times = "x"
	}
	return fmt.Sprintf("%d%s%d %s", w, times, h, im.Format())
}

func problem(r ref, err error) string {
	if missing(err) {
		return "not found: " + r.target
	}
	return r.target + ": " + err.Error()
}
