package pixels

import (
	"fmt"
	"slices"
	"strings"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	ID          = "pixels"
	viewID      = ID + ".canvas"
	editCommand = ID + ".edit"
	newCommand  = ID + ".new"
	newDocument = ID + ".new-document"
	category    = "Pixels"
)

type Plugin struct {
	h           plugin.Host
	views       map[int]*canvasView
	decor       map[int]*decorCache
	decorations bool
}

func New() *Plugin {
	return &Plugin{views: map[int]*canvasView{}, decor: map[int]*decorCache{}, decorations: true}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Pixels", Description: "Paint: pixel art stored as a fenced pixels block"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.AddView(plugin.ViewSpec{
		ID: viewID, Name: "Pixels", Description: "Pixel art stored as plain text", Icon: icons.Pixels,
		NewCommand: newDocument, OpenCommand: editCommand, Available: p.viewAvailable, Open: p.openView,
		Detected: func(d plugin.Document) bool {
			return d.Markdown().IsMarkdown() && len(px.FindBlocks(d.Buffer().Lines())) > 0
		},
	})
	h.AddCommand(plugin.Command{
		ID: editCommand, Title: "Edit Drawing", Category: category, Keys: []string{"alt+u"},
		Run: p.editDrawing,
	})
	h.AddCommand(plugin.Command{ID: newCommand, Title: "Insert Drawing…", Category: category, Run: p.promptNewDrawing})
	h.AddMenuItems(plugin.MenuInsert, 60, plugin.MenuItem{Command: newCommand, Title: "Drawing…"})
	h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if ctx.Doc == nil {
			return nil
		}
		if _, inside := blockContaining(px.FindBlocks(ctx.Doc.Buffer().Lines()), ctx.Pos.Line); !inside {
			return nil
		}
		return []plugin.MenuItem{plugin.CommandItem(editCommand)}
	})
	h.AddCommand(plugin.Command{ID: newDocument, Title: "New Picture…", Category: category, Run: p.promptNewPicture})
	p.registerCanvasCommands()
	h.AddDecorator(p.decorate)
	h.AddFoldProvider(p.foldProvider())
	h.AddDocumentListener(p.documentEvent)
	p.watchOptions()
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	if e.Kind == plugin.DocumentClosed && e.Doc != nil {
		delete(p.decor, e.Doc.ID())
		delete(p.views, e.Doc.ID())
	}
}

func (p *Plugin) activeView() *canvasView {
	d := p.h.ActiveDocument()
	if d == nil || p.h.ActiveViewID(d) != viewID {
		return nil
	}
	return p.views[d.ID()]
}

func (p *Plugin) report(action string, err error) {
	if err != nil {
		p.h.Toast(plugin.ToastError, action+": "+err.Error())
	}
}

func (p *Plugin) viewAvailable(d plugin.Document, line int) bool {
	return d.Markdown().IsMarkdown()
}

func (p *Plugin) openView(d plugin.Document, line int) plugin.DocumentView {
	lines := d.Buffer().Lines()
	blocks := px.FindBlocks(lines)
	index, ok := targetBlock(blocks, line)
	if !ok {
		return nil
	}
	canvas, err := px.ParseLines(blocks[index].Body(lines))
	if err != nil {
		return nil
	}
	v := newCanvasView(p, d, blocks, index, lines, canvas)
	p.views[d.ID()] = v
	return v
}

func (p *Plugin) editDrawing() {
	d := p.h.ActiveDocument()
	if d == nil {
		p.promptNewDrawing()
		return
	}
	if v := p.activeView(); v != nil {
		v.backToWrite()
		return
	}
	lines := d.Buffer().Lines()
	blocks := px.FindBlocks(lines)
	cursor := d.Buffer().Cursor().Line
	index, inside := blockContaining(blocks, cursor)
	switch {
	case len(blocks) == 0:
		p.h.Toast(plugin.ToastInfo, "No drawing here yet — pick one to insert")
		p.promptNewDrawing()
	case inside:
		p.openBlock(d, lines, blocks[index])
	case len(blocks) == 1:
		p.openBlock(d, lines, blocks[0])
	default:
		p.pickDrawing(d, lines, blocks)
	}
}

func (p *Plugin) openBlock(d plugin.Document, lines []string, b px.Block) {
	_, err := px.ParseLines(b.Body(lines))
	if err == nil {
		p.report("Pixels", p.h.OpenView(d, viewID, b.Start))
		return
	}
	count := 1
	if problems, ok := err.(px.ParseErrors); ok {
		count = len(problems)
	}
	start := b.Start
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Fix Drawing?",
		Message: plural(count, "problem") + ", starting at " + firstProblem(err, b) + ".\n\n" +
			"Rewrites the block: unknown pixels become transparent, rows pad to size, invalid headers drop (undoable).",
		Buttons: []plugin.Button{{Label: "Fix and Paint", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			if choice == 0 {
				p.repairAndOpen(d, start)
			}
		},
	})
}

func strayCloser(b px.Block, raw []string) int {
	marker := closingFence(b)
	for i, line := range raw {
		t := strings.TrimSpace(b.Unindent(line))
		if len(t) >= len(marker) && strings.Trim(t, marker[:1]) == "" {
			return i
		}
	}
	return -1
}

func repairedBody(b px.Block, raw []string) []string {
	if cut := strayCloser(b, raw); cut >= 0 {
		closed := b
		closed.Closed = true
		return slices.Concat(repairedBody(closed, raw[:cut]), []string{b.Indented(closingFence(b))}, raw[cut+1:])
	}
	canvas, _ := px.ParseLines(unindented(b, raw))
	body := keptBody(b, raw, canvas)
	if _, err := px.ParseLines(unindented(b, body)); err != nil {
		body = indented(b, px.FormatLines(canvas))
	}
	if !b.Closed {
		body = append(body, b.Indented(closingFence(b)))
	}
	return body
}

func (p *Plugin) repairAndOpen(d plugin.Document, start int) {
	lines := d.Buffer().Lines()
	for _, b := range px.FindBlocks(lines) {
		if b.Start != start {
			continue
		}
		last := max(b.Start, bodyEnd(b, len(lines))-1)
		replacement := append([]string{lines[b.Start]}, repairedBody(b, rawBody(lines, b))...)
		if err := d.ReplaceLines(b.Start, last, replacement); err != nil {
			p.report("Fix the drawing", err)
			return
		}
		p.report("Pixels", p.h.OpenView(d, viewID, b.Start))
		return
	}
	p.h.Toast(plugin.ToastWarn, "The drawing is gone")
}

func firstProblem(err error, b px.Block) string {
	if problems, ok := err.(px.ParseErrors); ok && len(problems) > 0 {
		return fmt.Sprintf("line %d: %s", b.Start+problems[0].Line+1, problems[0].Message)
	}
	return err.Error()
}

func (p *Plugin) pickDrawing(d plugin.Document, lines []string, blocks []px.Block) {
	items := make([]plugin.PickItem, len(blocks))
	for i, b := range blocks {
		detail := "needs fixing"
		if canvas, err := px.ParseLines(b.Body(lines)); err == nil {
			detail = p.describeCanvas(canvas)
		}
		items[i] = plugin.PickItem{
			Label: fmt.Sprintf("Drawing %d", i+1), Detail: detail, Hint: fmt.Sprintf("line %d", b.Start+1),
			Icon: icons.Pixels, HasIcon: true, Data: b,
		}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Edit Drawing", Placeholder: "Which drawing?", Items: items,
		OnAccept: func(item plugin.PickItem) { p.openBlock(d, lines, item.Data.(px.Block)) },
	})
}

func (p *Plugin) sizeLabel(width, height int) string {
	return fmt.Sprintf("%d%s%d", width, p.h.Icons().Glyph(icons.Times), height)
}

func (p *Plugin) describeCanvas(c *px.Canvas) string {
	return fmt.Sprintf("%s %s %s", p.sizeLabel(c.Width(), c.Height()), p.h.Icons().Glyph(icons.Separator), plural(visibleColours(c), "colour"))
}

func visibleColours(c *px.Canvas) int {
	count := 0
	for _, entry := range c.Palette() {
		if !entry.Transparent {
			count++
		}
	}
	return count
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
