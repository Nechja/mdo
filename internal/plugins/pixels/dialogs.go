package pixels

import (
	"errors"
	"fmt"
	"mdoffice/internal/icons"
	"path/filepath"
	"strconv"
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	colourDialogWidth    = 46
	colourDialogHeight   = 3
	resizeDialogWidth    = 46
	resizeDialogHeight   = 7
	defaultExportScale   = 8
	defaultImportColours = 16
	maxExportScale       = 64
)

type colourDialog struct {
	handle plugin.OverlayHandle
	input  *widget.Input
	accept func(colour px.RGB)
	live   func(colour px.RGB, valid bool)
}

func (v *canvasView) openColourDialog(title, initial string, accept func(px.RGB), live func(px.RGB, bool)) {
	d := &colourDialog{input: widget.NewInput(), accept: accept, live: live}
	d.input.Prefix = " "
	d.input.Placeholder = "#RRGGBB or a name"
	d.input.SetValue(initial)
	d.input.SelectAll()
	d.input.OnChange = func(string) { d.changed() }
	x, y := v.popoverCorner(colourDialogWidth, colourDialogHeight)
	d.handle = v.p.h.OpenOverlay(plugin.Overlay{
		Component: d, Title: title, Width: colourDialogWidth, Height: colourDialogHeight,
		Anchor: plugin.AnchorPoint, X: x, Y: y,
		OnClose: func() { v.preview = nil },
	})
}

func (d *colourDialog) colour() (px.RGB, bool) {
	text := strings.TrimSpace(d.input.Value())
	if colour, err := px.ParseHex(text); err == nil {
		return colour, true
	}
	return px.ColourByName(text)
}

func (d *colourDialog) changed() {
	if d.live != nil {
		colour, valid := d.colour()
		d.live(colour, valid)
	}
}

func (d *colourDialog) Draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	w := c.Width()
	c.Fill(c.Bounds(), surface)
	c.TextTruncated(1, 0, w-2, "A hex such as #E40303 or a name like olive", muted)
	swatch := draw.Rect{X: w - 9, Y: 1, W: 8, H: 1}
	d.input.Draw(c.Sub(draw.Rect{Y: 1, W: w - 10, H: 1}), focused)
	colour, valid := d.colour()
	if !valid {
		c.TextCentered(swatch, "?", muted)
		c.TextTruncated(1, 2, w-2, "Not a colour yet", c.StyleOn(theme.GutterError, theme.Dialog))
		return
	}
	c.Fill(swatch, draw.Style{BG: rgb(colour)})
	c.TextCentered(swatch, px.Hex(colour), draw.Style{FG: rgb(contrastOn(colour, c.Theme().MinContrast(theme.TierBody))), BG: rgb(colour)})
	c.TextTruncated(1, 2, w-2, c.Icons().Label("Enter accept · Esc cancel"), muted)
}

func (d *colourDialog) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "enter":
		if colour, valid := d.colour(); valid {
			d.handle.Close()
			d.accept(colour)
		}
	case "esc":
		d.handle.Close()
	default:
		d.input.HandleKey(e)
	}
	return true
}

func (d *colourDialog) HandleMouse(plugin.MouseEvent) bool { return true }

func (d *colourDialog) HandlePaste(text string) bool { return d.input.HandlePaste(text) }

func (v *canvasView) promptAddColour() {
	v.openColourDialog("Add Colour", "#", v.addColour, nil)
}

func (v *canvasView) promptEditColour() {
	index := v.primary
	entry, ok := v.composite().Entry(index)
	if !ok || entry.Transparent {
		v.p.h.Toast(plugin.ToastInfo, "Transparent has no colour to edit, pick another swatch")
		return
	}
	live := func(colour px.RGB, valid bool) {
		v.preview = nil
		if valid {
			v.preview = v.composite().Clone()
			v.preview.SetColour(index, colour)
		}
	}
	v.openColourDialog("Edit Colour "+string(entry.Key), px.Hex(entry.Colour), func(colour px.RGB) { v.recolour(index, colour) }, live)
}

type resizeDialog struct {
	v             *canvasView
	handle        plugin.OverlayHandle
	width, height *widget.Input
	anchor        px.Anchor
	focus         int
	fields        [2]draw.Rect
	grid          draw.Rect
}

const (
	focusWidth = iota
	focusHeight
	focusAnchor
	focusCount
)

func (v *canvasView) promptResize() {
	c := v.composite()
	d := &resizeDialog{v: v, width: widget.NewInput(), height: widget.NewInput(), anchor: px.AnchorTopLeft}
	d.width.SetValue(strconv.Itoa(c.Width()))
	d.height.SetValue(strconv.Itoa(c.Height()))
	d.width.SelectAll()
	d.width.OnPress = func() { d.focus = focusWidth }
	d.height.OnPress = func() { d.focus = focusHeight }
	d.handle = v.p.h.OpenOverlay(plugin.Overlay{
		Component: d, Title: "Resize Canvas", Width: resizeDialogWidth, Height: resizeDialogHeight, Modal: true,
	})
}

func (d *resizeDialog) size() (width, height int, problem string) {
	width, okWidth := parseSide(d.width.Value())
	height, okHeight := parseSide(d.height.Value())
	if !okWidth || !okHeight || width < 1 || height < 1 || width > maxCanvasSide || height > maxCanvasSide {
		return 0, 0, fmt.Sprintf("Each side is a number from 1 to %d", maxCanvasSide)
	}
	return width, height, ""
}

func (d *resizeDialog) input() *widget.Input {
	switch d.focus {
	case focusWidth:
		return d.width
	case focusHeight:
		return d.height
	}
	return nil
}

func (d *resizeDialog) setFocus(focus int) {
	d.focus = (focus + focusCount) % focusCount
	if input := d.input(); input != nil {
		input.SelectAll()
	}
}

func (d *resizeDialog) Draw(c draw.Canvas, focused bool) {
	surface := c.Style(theme.Dialog)
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	w := c.Width()
	c.Fill(c.Bounds(), surface)
	c.Text(1, 0, "Width", muted)
	c.Text(1, 1, "Height", muted)
	d.fields = [2]draw.Rect{{X: 9, Y: 0, W: 8, H: 1}, {X: 9, Y: 1, W: 8, H: 1}}
	d.width.Draw(c.Sub(d.fields[0]), focused && d.focus == focusWidth)
	d.height.Draw(c.Sub(d.fields[1]), focused && d.focus == focusHeight)
	current := d.v.composite()
	c.Text(19, 0, "pixels, now "+d.v.sizeLabel(current.Width(), current.Height()), muted)
	c.Text(1, 3, "Anchor", muted)
	d.grid = draw.Rect{X: 9, Y: 3, W: 9, H: 3}
	on, off := c.Icons().Glyph(icons.Anchor), c.Icons().Glyph(icons.MiddleDot)
	for i := 0; i < 9; i++ {
		cell := draw.Rect{X: d.grid.X + (i%3)*3, Y: d.grid.Y + i/3, W: 3, H: 1}
		st, glyph := c.Style(theme.Button), off
		if px.Anchor(i) == d.anchor {
			glyph = on
			st = c.Style(theme.ButtonFocused)
			if d.focus != focusAnchor {
				st = c.Style(theme.Button).With(draw.Bold)
			}
		}
		c.Fill(cell, st)
		c.Text(cell.X+1, cell.Y, glyph, st)
	}
	c.Text(19, 3, "The picture stays at", muted)
	c.Text(19, 4, anchorNames[d.anchor], text)
	hint, st := "Tab moves, arrows pick anchor, Enter resizes", muted
	if _, _, problem := d.size(); problem != "" {
		hint, st = problem, c.StyleOn(theme.GutterError, theme.Dialog)
	}
	c.TextTruncated(1, 6, w-2, hint, st)
}

var anchorNames = [9]string{
	"the top left", "the top", "the top right", "the left", "the centre", "the right",
	"the bottom left", "the bottom", "the bottom right",
}

func (d *resizeDialog) moveAnchor(dx, dy int) {
	column := max(0, min(2, int(d.anchor)%3+dx))
	row := max(0, min(2, int(d.anchor)/3+dy))
	d.anchor = px.Anchor(row*3 + column)
}

func (d *resizeDialog) accept() {
	width, height, problem := d.size()
	if problem != "" {
		return
	}
	anchor := d.anchor
	d.handle.Close()
	d.v.origin = px.Point{}
	d.v.apply(func(c *px.Canvas) px.Rect { return c.Resize(width, height, anchor) })
}

func (d *resizeDialog) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "enter":
		d.accept()
		return true
	case "esc":
		d.handle.Close()
		return true
	case "tab":
		d.setFocus(d.focus + 1)
		return true
	case "shift+tab":
		d.setFocus(d.focus - 1)
		return true
	}
	if input := d.input(); input != nil {
		if e.Key == "down" || e.Key == "up" {
			d.setFocus(d.focus + map[string]int{"down": 1, "up": -1}[e.Key])
			return true
		}
		input.HandleKey(e)
		return true
	}
	if dx, dy, ok := arrowDelta(e.Key); ok {
		d.moveAnchor(sign(dx)*min(1, absolute(dx)), sign(dy)*min(1, absolute(dy)))
	}
	return true
}

func (d *resizeDialog) HandleMouse(e plugin.MouseEvent) bool {
	if e.Action != draw.MousePress {
		return true
	}
	if d.grid.Contains(e.X, e.Y) {
		d.focus = focusAnchor
		d.anchor = px.Anchor((e.Y-d.grid.Y)*3 + (e.X-d.grid.X)/3)
	}
	return true
}

func (d *resizeDialog) HandlePaste(text string) bool {
	if input := d.input(); input != nil {
		return input.HandlePaste(text)
	}
	return true
}

type paletteChoice struct {
	name    string
	colours []px.RGB
}

func (p *Plugin) themeStripes() []px.RGB {
	var colours []px.RGB
	seen := map[px.RGB]bool{}
	for _, stripe := range p.h.Theme().Stripes() {
		r, g, b := stripe.RGB8()
		colour := theme.RGB(r, g, b)
		if !seen[colour] {
			seen[colour] = true
			colours = append(colours, colour)
		}
	}
	return colours
}

func (p *Plugin) flagChoices() []paletteChoice {
	var choices []paletteChoice
	if stripes := p.themeStripes(); len(stripes) > 0 {
		choices = append(choices, paletteChoice{name: p.h.Theme().Name + " stripes", colours: stripes})
	}
	earth := px.EarthPalette()
	choices = append(choices, paletteChoice{name: earth.Name, colours: earth.Colours})
	for _, flag := range px.FlagPalettes() {
		choices = append(choices, paletteChoice{name: flag.Name, colours: flag.Colours})
	}
	return choices
}

func (v *canvasView) popoverCorner(width, height int) (x, y int) {
	strip := v.layout.palette
	return v.screen.X + strip.W - width - 3, v.screen.Y + strip.Y - height - 2
}

func (v *canvasView) pickFlagPalette() {
	choices := v.p.flagChoices()
	chooser := &paletteChooser{
		choices: choices,
		highlight: func(choice paletteChoice) {
			v.preview = nil
			if len(choice.colours) == 0 {
				return
			}
			v.preview = v.composite().Clone()
			v.preview.RemapPalette(choice.colours)
		},
		accept: func(choice paletteChoice) {
			v.preview = nil
			v.remapPalette(choice.colours)
			v.say("Palette is now %s", choice.name)
		},
	}
	width, height := chooser.size()
	x, y := v.popoverCorner(width, height)
	chooser.open(v.p.h, plugin.Overlay{
		Title: "Palette from Flag", Anchor: plugin.AnchorPoint, X: x, Y: y,
		OnClose: func() { v.preview = nil },
	})
}

func (v *canvasView) colourItems(skip int) []plugin.PickItem {
	c := v.composite()
	usage := c.ColourUsage()
	var items []plugin.PickItem
	for i, entry := range c.Palette() {
		if i == skip {
			continue
		}
		label := string(entry.Key) + "  transparent"
		if !entry.Transparent {
			label = strings.TrimSpace(string(entry.Key) + "  " + px.Hex(entry.Colour) + " " + entry.Name)
		}
		items = append(items, plugin.PickItem{
			Label: label, Detail: plural(usage[i], "pixel"), Current: i == int(v.primary), Data: uint8(i),
		})
	}
	return items
}

func (v *canvasView) pickReplaceColour() {
	v.p.h.Pick(plugin.PickOptions{
		Title: "Replace Colour", Placeholder: "Which colour should go?", Items: v.colourItems(-1),
		OnAccept: func(from plugin.PickItem) {
			source := from.Data.(uint8)
			v.p.h.Pick(plugin.PickOptions{
				Title: "Replace Colour", Placeholder: "Paint those pixels with", Items: v.colourItems(int(source)),
				OnAccept: func(to plugin.PickItem) { v.replaceColour(source, to.Data.(uint8)) },
			})
		},
	})
}

func (v *canvasView) exportPath() string {
	dir, stem := v.p.h.VaultRoot(), "drawing"
	if !v.doc.Untitled() {
		dir = filepath.Dir(v.doc.Path())
		stem = strings.TrimSuffix(filepath.Base(v.doc.Path()), filepath.Ext(v.doc.Path()))
	}
	if v.siblings > 1 {
		stem += "-" + strconv.Itoa(v.ordinal+1)
	}
	return filepath.ToSlash(filepath.Join(dir, stem+".png"))
}

func (v *canvasView) promptExport() {
	v.p.h.Prompt(plugin.PromptOptions{
		Title: "Export PNG", Label: "Scale: how many image pixels per drawing pixel", Initial: strconv.Itoa(defaultExportScale),
		Validate: func(value string) string {
			if scale, ok := parseSide(value); !ok || scale < 1 || scale > maxExportScale {
				return fmt.Sprintf("A whole number from 1 to %d", maxExportScale)
			}
			return ""
		},
		OnAccept: func(value string) {
			scale, _ := parseSide(value)
			v.exportPNG(scale)
		},
	})
}

func (v *canvasView) exportPNG(scale int) {
	path := v.exportPath()
	if _, err := v.p.h.FS().Stat(path); err != nil {
		v.writePNG(path, scale)
		return
	}
	v.p.h.Confirm(plugin.ConfirmOptions{
		Title: "Replace File?", Message: v.p.h.RelPath(path) + " already exists.",
		Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(choice int) {
			if choice == 0 && !v.closed {
				v.writePNG(path, scale)
			}
		},
	})
}

func (v *canvasView) writePNG(path string, scale int) {
	canvas := v.composite().Clone()
	fs := v.p.h.FS()
	plugin.Async(v.p.h, func() (string, error) {
		data, err := px.EncodePNG(canvas, scale)
		if err != nil {
			return "", err
		}
		return path, fs.WriteFile(path, data)
	}, func(written string, err error) {
		if err != nil {
			v.p.h.Toast(plugin.ToastError, "Export PNG: "+err.Error())
			return
		}
		v.p.h.Toast(plugin.ToastSuccess, "Exported "+v.p.h.RelPath(written))
	})
}

func (v *canvasView) pngFiles(prefix string) []string {
	var matches []string
	for _, file := range v.p.h.Files() {
		rel := v.p.h.RelPath(file)
		if strings.EqualFold(filepath.Ext(rel), ".png") && strings.HasPrefix(rel, prefix) {
			matches = append(matches, rel)
		}
	}
	return matches
}

func (v *canvasView) resolvePath(value string) string {
	value = strings.TrimSpace(value)
	if filepath.IsAbs(value) {
		return filepath.ToSlash(value)
	}
	return filepath.ToSlash(filepath.Join(v.p.h.VaultRoot(), value))
}

func (v *canvasView) promptImport() {
	fs := v.p.h.FS()
	v.p.h.Prompt(plugin.PromptOptions{
		Title: "Import PNG", Label: "Path of a PNG, relative to the notes folder. It replaces this drawing.", Placeholder: "assets/sprite.png",
		Complete: v.pngFiles,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "A file path is needed"
			}
			if info, err := fs.Stat(v.resolvePath(value)); err != nil || info.IsDir() {
				return "No such file"
			}
			return ""
		},
		OnAccept: func(value string) { v.readImport(v.resolvePath(value)) },
	})
}

type importSource struct {
	name string
	data []byte
	info px.PNGInfo
}

func importProblem(name string, err error) string {
	if errors.Is(err, px.ErrImageTooLarge) {
		return fmt.Sprintf("%s is larger than %d pixels a side", name, px.MaxImportSide)
	}
	return name + " is not a PNG image"
}

func (v *canvasView) readImport(path string) {
	fs := v.p.h.FS()
	name := filepath.Base(path)
	done := v.p.h.Busy("Reading " + name)
	plugin.Async(v.p.h, func() (importSource, error) {
		data, err := fs.ReadFile(path)
		if err != nil {
			return importSource{}, err
		}
		info, err := px.InspectPNG(data)
		if err != nil {
			return importSource{}, errors.New(importProblem(name, err))
		}
		return importSource{name: name, data: data, info: info}, nil
	}, func(source importSource, err error) {
		done()
		switch {
		case err != nil:
			v.p.h.Toast(plugin.ToastError, "Import PNG: "+err.Error())
		case !v.closed:
			v.promptImportSize(source)
		}
	})
}

func (v *canvasView) promptImportSize(source importSource) {
	info := source.info
	nativeWidth, nativeHeight := info.Width/max(1, info.Scale), info.Height/max(1, info.Scale)
	width, height := px.FitSize(info.Width, info.Height, min(nativeWidth, maxCanvasSide), min(nativeHeight, maxCanvasSide))
	label := fmt.Sprintf("Target size in pixels. The image is %s and keeps its shape inside that size.", v.sizeLabel(info.Width, info.Height))
	if info.Scale > 1 {
		label = fmt.Sprintf("Target size in pixels. The image is %s: %s pixels drawn %d times larger.", v.sizeLabel(info.Width, info.Height), v.sizeLabel(nativeWidth, nativeHeight), info.Scale)
	}
	v.p.h.Prompt(plugin.PromptOptions{
		Title:   "Import PNG",
		Label:   label,
		Initial: fmt.Sprintf("%dx%d", width, height),
		Validate: func(value string) string {
			width, height, ok := parseSize(value)
			if !ok || width < 1 || height < 1 || width > maxCanvasSide || height > maxCanvasSide {
				return fmt.Sprintf("A size such as 32x32, up to %d a side", maxCanvasSide)
			}
			return ""
		},
		OnAccept: func(value string) {
			width, height, _ := parseSize(value)
			width, height = px.FitSize(source.info.Width, source.info.Height, width, height)
			v.promptImportColours(source, width, height)
		},
	})
}

func (v *canvasView) promptImportColours(source importSource, width, height int) {
	v.p.h.Prompt(plugin.PromptOptions{
		Title: "Import PNG", Label: "The most colours the palette may get", Initial: strconv.Itoa(min(max(defaultImportColours, source.info.Colours), px.MaxPaletteSize-1)),
		Validate: func(value string) string {
			if colours, ok := parseSide(value); !ok || colours < 1 || colours > px.MaxPaletteSize-1 {
				return fmt.Sprintf("A whole number from 1 to %d", px.MaxPaletteSize-1)
			}
			return ""
		},
		OnAccept: func(value string) {
			colours, _ := parseSide(value)
			v.importPNG(source, px.ImportOptions{Width: width, Height: height, MaxColours: colours})
		},
	})
}

func (v *canvasView) importPNG(source importSource, options px.ImportOptions) {
	done := v.p.h.Busy("Importing " + source.name)
	plugin.Async(v.p.h, func() (*px.Canvas, error) {
		return px.ImportPNG(source.data, options)
	}, func(imported *px.Canvas, err error) {
		done()
		if err != nil {
			v.p.h.Toast(plugin.ToastError, "Import PNG: "+importProblem(source.name, err))
			return
		}
		if v.closed {
			return
		}
		v.replaceCanvas(imported)
		v.p.h.Toast(plugin.ToastSuccess, fmt.Sprintf("Imported %s as %s", source.name, v.p.describeCanvas(imported)))
	})
}

func (v *canvasView) replaceCanvas(replacement *px.Canvas) {
	v.cancelInteraction()
	replacement.AdoptPaletteNames(v.composite().Palette())
	v.ed.Apply(func(c *px.Canvas) px.Rect {
		meta := c.Meta
		*c = *replacement.Clone()
		c.Meta = meta
		return c.Bounds()
	})
	v.primary, v.secondary = firstOpaque(v.composite()), v.composite().TransparentIndex()
	v.zoom, v.origin = 0, px.Point{}
	v.commit()
}
