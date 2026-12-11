package pixels

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/settings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
)

const (
	minNewSide     = 8
	maxNewSide     = 128
	maxCanvasSide  = 256
	classicPalette = "Classic 16 colours"
)

func validateNewSize(value string) string {
	width, height, ok := parseSize(value)
	if !ok || width < minNewSide || height < minNewSide || width > maxNewSide || height > maxNewSide {
		return fmt.Sprintf("A size such as 16x16, from %d to %d a side", minNewSide, maxNewSide)
	}
	return ""
}

func (p *Plugin) promptNewDrawing() { p.promptNew("", defaultSize()) }

func defaultSize() string { return fmt.Sprintf("%dx%d", px.DefaultSide, px.DefaultSide) }

func (p *Plugin) promptNewPicture() { p.askPictureName("Picture", defaultSize()) }

func (p *Plugin) askPictureName(name, size string) {
	p.h.Prompt(plugin.PromptOptions{
		Title:   "New Picture",
		Label:   "Picture name",
		Initial: name,
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Enter a name"
			}
			return ""
		},
		OnAccept: func(value string) { p.promptNew(strings.TrimSpace(value), size) },
	})
}

func (p *Plugin) promptNew(picture, size string) {
	title := "Insert Drawing"
	if picture != "" {
		title = "New Picture"
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:    title,
		Label:    fmt.Sprintf("Canvas size in pixels, %d to %d a side. One number makes a square.", minNewSide, maxNewSide),
		Initial:  size,
		Validate: validateNewSize,
		OnAccept: func(value string) {
			width, height, _ := parseSize(value)
			p.pickNewPalette(width, height, picture, strings.TrimSpace(value))
		},
		OnCancel: func() {
			if picture != "" {
				p.askPictureName(picture, size)
			}
		},
	})
}

func (p *Plugin) newPaletteChoices() []paletteChoice {
	flags := p.flagChoices()
	choices := make([]paletteChoice, 0, len(flags)+1)
	if len(flags) > 0 && strings.HasSuffix(flags[0].name, " stripes") {
		choices = append(choices, flags[0])
		flags = flags[1:]
	}
	choices = append(choices, paletteChoice{name: classicPalette})
	return append(choices, flags...)
}

func paletteEntries(choice paletteChoice) []px.PaletteEntry {
	if choice.colours == nil {
		return px.DefaultPalette()
	}
	return append([]px.PaletteEntry{{Key: '.', Transparent: true}}, px.NamedEntries(choice.colours)...)
}

func (p *Plugin) pickNewPalette(width, height int, picture, size string) {
	chooser := &paletteChooser{
		choices: p.newPaletteChoices(),
		accept: func(choice paletteChoice) {
			p.createDrawing(px.NewWithPalette(width, height, paletteEntries(choice)), picture)
		},
		cancel: func() { p.promptNew(picture, size) },
	}
	chooser.open(p.h, plugin.Overlay{
		Title: "Palette for the " + p.sizeLabel(width, height) + " drawing", Anchor: plugin.AnchorTop, Modal: true,
	})
}

func (p *Plugin) createDrawing(canvas *px.Canvas, picture string) {
	block := px.FencedBlock(canvas)
	d := p.h.ActiveDocument()
	if picture != "" {
		d = p.h.NewDocument("# " + picture + "\n\n" + strings.Join(block, "\n") + "\n")
		p.nameAfter(d, picture)
		p.report("Pixels", p.h.OpenView(d, viewID, 2))
		return
	}
	if d == nil {
		d = p.h.NewDocument(strings.Join(block, "\n") + "\n")
		p.report("Pixels", p.h.OpenView(d, viewID, 0))
		return
	}
	line := d.Buffer().Cursor().Line
	if v := p.activeView(); v != nil {
		v.finishPen()
		line = v.block.End
	}
	start, err := insertBlock(d, block, line)
	if err != nil {
		p.report("Insert Drawing", err)
		return
	}
	p.report("Pixels", p.h.OpenView(d, viewID, start))
}

func (p *Plugin) nameAfter(d plugin.Document, picture string) {
	root := p.h.VaultRoot()
	stem := strings.Trim(strings.Map(func(r rune) rune {
		if strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, picture), " .")
	if root == "" || stem == "" {
		return
	}
	if settings.HomeLike(root, p.h.Getenv) || !plugin.FolderWritable(p.h) {
		p.h.PromptSaveAs(d)
		return
	}
	for i := 1; i < 100; i++ {
		name := stem
		if i > 1 {
			name = fmt.Sprintf("%s %d", stem, i)
		}
		target := filepath.Join(root, name+".md")
		if p.h.VaultFiles().Exists(target) {
			continue
		}
		p.report("New Picture", p.h.SaveDocumentAs(d, target))
		return
	}
}

func blank(line string) bool { return strings.TrimSpace(line) == "" }

func startsBlock(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func insertionLine(lines []string, line int) (at int, inside bool) {
	at = max(0, min(line, len(lines)-1))
	if end, ok := px.FenceEnd(lines, at); ok {
		return end, true
	}
	if blank(lines[at]) || startsBlock(lines[at]) {
		return at, false
	}
	for at+1 < len(lines) && !blank(lines[at+1]) && !startsBlock(lines[at+1]) {
		at++
	}
	return at, false
}

func insertBlock(d plugin.Document, block []string, line int) (start int, err error) {
	lines := d.Buffer().Lines()
	at, inside := insertionLine(lines, line)
	var after []string
	if at+1 < len(lines) && !blank(lines[at+1]) {
		after = []string{""}
	}
	if blank(lines[at]) && !inside {
		var replacement []string
		if at > 0 && !blank(lines[at-1]) {
			replacement = append(replacement, "")
		}
		start = at + len(replacement)
		return start, d.ReplaceLines(at, at, slices.Concat(replacement, block, after))
	}
	if at+1 < len(lines) {
		next := buffer.Pos{Line: at + 1}
		d.Buffer().MoveTo(next, false)
		text := "\n" + strings.Join(slices.Concat(block, after), "\n") + "\n"
		return at + 2, d.Apply([]buffer.Edit{{Range: buffer.Range{Start: next, End: next}, Text: text}})
	}
	end := buffer.Pos{Line: at, Col: len(lines[at])}
	text := "\n\n" + strings.Join(block, "\n")
	return at + 2, d.Apply([]buffer.Edit{{Range: buffer.Range{Start: end, End: end}, Text: text}})
}
