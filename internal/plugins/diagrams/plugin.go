package diagrams

import (
	"fmt"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	ID             = "diagrams"
	AppName        = "Diagrams"
	viewID         = ID + ".canvas"
	editCommand    = ID + ".edit"
	insertCommand  = ID + ".insert"
	newDocument    = ID + ".new-document"
	previewCommand = ID + ".previews"
	category       = AppName
	editKey        = "alt+shift+m"

	optionPreviews = "write_previews"
)

type Plugin struct {
	h        plugin.Host
	views    map[int]*diagramView
	decor    map[int]*decorCache
	pictures *pictureCache
	pending  map[pictureKey]bool
	stale    map[staleKey]preview
	previews bool
}

func New() *Plugin {
	return &Plugin{views: map[int]*diagramView{}, decor: map[int]*decorCache{}, pictures: newPictureCache(), pending: map[pictureKey]bool{}, stale: map[staleKey]preview{}, previews: true}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: AppName, Description: "Diagrams: mermaid blocks drawn and edited in the terminal"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.AddView(plugin.ViewSpec{
		ID: viewID, Name: AppName, Description: "Mermaid diagrams drawn as boxes and arrows", Icon: icons.Outline,
		NewCommand: newDocument, Available: p.viewAvailable, Open: p.openView,
	})
	h.AddCommand(plugin.Command{ID: editCommand, Title: "Edit Diagram", Category: category, Keys: []string{editKey}, Run: p.editDiagram})
	h.AddCommand(plugin.Command{ID: insertCommand, Title: "Insert Diagram…", Category: category, Run: p.pickInsert})
	h.AddCommand(plugin.Command{ID: newDocument, Title: "New Diagram…", Category: category, Run: p.pickNewDocument})
	h.AddCommand(plugin.Command{
		ID: previewCommand, Title: "Diagram Previews in Write", Category: category,
		Checked: func() bool { return p.previews }, Run: p.togglePreviews,
	})
	for _, t := range templates {
		t := t
		h.AddCommand(plugin.Command{
			ID: ID + ".insert-" + t.id, Title: "Insert " + t.name, Category: category,
			Run: func() { p.insertTemplate(t) },
		})
	}
	h.AddMenuItems(plugin.MenuInsert, 62, plugin.CommandItem(insertCommand))
	h.AddMenuItems(plugin.MenuFile, 13, plugin.CommandItem(newDocument))
	h.AddMenuItems(plugin.MenuTools, 31, plugin.CommandItem(editCommand))
	p.registerViewCommands()
	h.AddDecorator(p.decorate)
	h.AddHoverProvider(p.hover)
	h.AddDocumentListener(p.documentEvent)
	p.watchOptions()
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	if e.Kind == plugin.DocumentClosed && e.Doc != nil {
		delete(p.decor, e.Doc.ID())
		delete(p.views, e.Doc.ID())
		for key := range p.stale {
			if key.doc == e.Doc.ID() {
				delete(p.stale, key)
			}
		}
	}
}

func (p *Plugin) activeView() *diagramView {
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
	if !d.Markdown().IsMarkdown() {
		return false
	}
	_, ok := targetBlock(diagram.FindBlocks(documentLines(d)), line)
	return ok
}

func (p *Plugin) openView(d plugin.Document, line int) plugin.DocumentView {
	lines := documentLines(d)
	blocks := diagram.FindBlocks(lines)
	index, ok := targetBlock(blocks, line)
	if !ok {
		return nil
	}
	v := newDiagramView(p, d, blocks, index, lines)
	p.views[d.ID()] = v
	return v
}

func (p *Plugin) editDiagram() {
	d := p.h.ActiveDocument()
	if d == nil {
		p.pickNewDocument()
		return
	}
	if v := p.activeView(); v != nil {
		v.backToWrite()
		return
	}
	lines := documentLines(d)
	blocks := diagram.FindBlocks(lines)
	cursor := d.Buffer().Cursor().Line
	index, inside := blockContaining(blocks, cursor)
	switch {
	case len(blocks) == 0:
		p.h.Toast(plugin.ToastInfo, "No diagram here yet, so let us make one")
		p.pickInsert()
	case inside:
		p.openBlock(d, blocks[index])
	case len(blocks) == 1:
		p.openBlock(d, blocks[0])
	default:
		p.pickDiagram(d, lines, blocks)
	}
}

func (p *Plugin) openBlock(d plugin.Document, b diagram.Block) {
	p.report(AppName, p.h.OpenView(d, viewID, b.Start))
}

func (p *Plugin) pickDiagram(d plugin.Document, lines []string, blocks []diagram.Block) {
	items := make([]plugin.PickItem, len(blocks))
	for i, b := range blocks {
		pic := p.pictures.get(b.Body(lines), false)
		items[i] = plugin.PickItem{
			Label: fmt.Sprintf("Diagram %d", i+1), Detail: describe(pic), Hint: fmt.Sprintf("line %d", b.Start+1),
			Icon: icons.Outline, HasIcon: true, Data: b,
		}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Edit Diagram", Placeholder: "Which diagram?", Items: items,
		OnAccept: func(item plugin.PickItem) { p.openBlock(d, item.Data.(diagram.Block)) },
	})
}

func (p *Plugin) togglePreviews() {
	p.previews = !p.previews
	if err := p.h.SetOption(optionPreviews, p.previews); err != nil {
		p.h.Logf("diagrams: saving %s: %v", optionPreviews, err)
	}
	p.decor = map[int]*decorCache{}
	p.h.Redraw()
}

func (p *Plugin) declareOptions() {
	declarer, ok := p.h.(plugin.OptionRegistrar)
	if !ok {
		return
	}
	declarer.DeclareOptions(plugin.OptionSpec{
		Key: optionPreviews, Label: "Diagrams in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Draw each mermaid block as a diagram beside its text while writing.",
	})
}

func (p *Plugin) readOptions() {
	p.previews = true
	if v, ok := p.h.Option(optionPreviews); ok {
		if enabled, isBool := v.(bool); isBool {
			p.previews = enabled
		}
	}
}

func (p *Plugin) watchOptions() {
	p.declareOptions()
	p.readOptions()
	p.h.AddSettingsListener(func(settings.Settings) {
		was := p.previews
		p.readOptions()
		if was != p.previews {
			p.decor = map[int]*decorCache{}
			p.h.Redraw()
		}
	})
}

func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func fmtCount(n int) string { return fmt.Sprint(n) }
