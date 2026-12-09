package images

import (
	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func (p *Plugin) imageUnderCursor() (*load, bool) {
	d := p.writable()
	if d == nil {
		return nil, false
	}
	return p.imageAt(d, d.Buffer().Cursor().Line)
}

func (p *Plugin) viewImageUnderCursor() {
	l, ok := p.imageUnderCursor()
	if !ok {
		p.h.Toast(plugin.ToastInfo, "Put the cursor on an image link to view it")
		return
	}
	p.viewLoad(l)
}

func (p *Plugin) viewLoad(l *load) {
	title := p.h.RelPath(l.path) + " " + p.dot() + " " + p.dimensions(l.picture)
	if im := p.imageOf(l); im != nil {
		p.view(im, title)
		return
	}
	path, src := l.path, p.h.FS()
	p.h.Go(func() any {
		im, err := imagecell.Load(src, path)
		if err != nil {
			return nil
		}
		return im
	}, func(result any) {
		if im, ok := result.(*imagecell.Image); ok {
			p.view(im, title)
		}
	})
}

func (p *Plugin) view(im *imagecell.Image, title string) {
	sw, sh := p.h.ScreenSize()
	v := &imageView{p: p, image: im, label: title}
	w, h := im.Fit(max(10, sw-6), max(3, sh-6))
	p.h.OpenOverlay(plugin.Overlay{
		Component: v, Title: title, Width: max(w, min(sw-6, len([]rune(title))+4)) + 2, Height: h + 2,
		Anchor: plugin.AnchorCenter, Modal: true, DismissOutside: true,
	})
}

type imageView struct {
	p     *Plugin
	image *imagecell.Image
	label string
}

func (v *imageView) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	surface := c.Style(theme.EditorBG)
	c.Clear(surface)
	if c.Monochrome() || v.p.ascii() || v.p.colourless() {
		rows := imagecell.Placeholder(v.label, "", w, h, v.p.ascii())
		top := (h - len(rows)) / 2
		for y, row := range rows {
			c.Text(0, top+y, imagecell.Text(row), c.Style(theme.TextMuted))
		}
		return
	}
	cells := v.image.Cells(w, h, imagecell.ModeTrueColor, v.p.background())
	top := (h - len(cells)) / 2
	for y, row := range cells {
		left := (w - len(row)) / 2
		for x, cell := range row {
			if cell.Text == "" {
				continue
			}
			st := surface
			if cell.HasFG {
				st.FG = rgb(cell.FG)
			}
			if cell.HasBG {
				st.BG = rgb(cell.BG)
			}
			c.Set(left+x, top+y, cell.Text, 1, st)
		}
	}
}

func (v *imageView) HandleKey(plugin.KeyEvent) bool { return false }

func (v *imageView) HandleMouse(plugin.MouseEvent) bool { return false }
