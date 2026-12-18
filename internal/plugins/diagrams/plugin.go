package diagrams

import (
	"fmt"
	"mdoffice/internal/core/templates"
	"strings"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/mermaid"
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

	optionPreviews   = "write_previews"
	optionFoldSource = "fold_source"
)

type Plugin struct {
	h        plugin.Host
	views    map[int]*diagramView
	decor    map[int]*decorCache
	pictures *pictureCache
	jobs     map[staleKey]*jobSlot
	stale    map[staleKey]preview
	previews bool
	hinting  bool
	mirrored map[string]bool
}

func New() *Plugin {
	return &Plugin{views: map[int]*diagramView{}, decor: map[int]*decorCache{}, pictures: newPictureCache(), jobs: map[staleKey]*jobSlot{}, stale: map[staleKey]preview{}, mirrored: map[string]bool{}, previews: true}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: AppName, Description: "Diagrams: mermaid blocks drawn and edited in the terminal", Remembers: []string{optionKeysHint}}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	h.AddView(plugin.ViewSpec{
		ID: viewID, Name: AppName, Description: "Flowcharts and diagrams", Icon: icons.Diagram,
		NewCommand: newDocument, OpenCommand: editCommand, Available: p.viewAvailable, Open: p.openView,
		Detected: func(d plugin.Document) bool {
			return d.Markdown().IsMarkdown() && len(diagram.FindBlocks(d.Buffer().Lines())) > 0
		},
	})
	plugin.TemplateKindsOf(h).Register(h, string(templates.Diagram), func(d plugin.Document) string { p.openCreated(d); return "" })
	h.AddCommand(plugin.Command{ID: editCommand, Title: "Edit Diagram", Category: category, Keys: []string{editKey}, Run: p.editDiagram})
	h.AddCommand(plugin.Command{ID: insertCommand, Title: "Insert Diagram…", Category: category, Keywords: []string{"chart", "pie chart", "graph", "flowchart"}, Run: p.pickInsert})
	h.AddCommand(plugin.Command{ID: newDocument, Title: "New Diagram…", Category: category, Run: p.pickNewDocument})
	h.AddCommand(plugin.Command{
		ID: previewCommand, Title: "Diagram Previews in Write", Category: category,
		Checked: func() bool { return p.previews }, Run: p.togglePreviews,
	})
	h.AddMenuItems(plugin.MenuInsert, 60, plugin.MenuItem{Command: insertCommand, Title: "Diagram…"})
	h.AddContextMenu(plugin.ContextEditor, func(ctx plugin.ContextInfo) []plugin.MenuItem {
		if ctx.Doc == nil {
			return nil
		}
		if _, inside := blockContaining(diagram.FindBlocks(ctx.Doc.Buffer().Lines()), ctx.Pos.Line); !inside {
			return nil
		}
		return []plugin.MenuItem{plugin.CommandItem(editCommand)}
	})
	h.AddDecorator(p.decorate)
	h.AddFoldProvider(p.foldProvider())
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
	return d.Markdown().IsMarkdown()
}

func (p *Plugin) openView(d plugin.Document, line int) plugin.DocumentView {
	lines := d.Buffer().Lines()
	blocks := diagram.FindBlocks(lines)
	index, ok := targetBlock(blocks, line)
	if !ok {
		return nil
	}
	v := newDiagramView(p, d, blocks, index, lines)
	p.views[d.ID()] = v
	p.mirrorInsertCommands()
	if v.editable() {
		p.firstTimeHint()
	}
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
	lines := d.Buffer().Lines()
	blocks := diagram.FindBlocks(lines)
	cursor := d.Buffer().Cursor().Line
	index, inside := blockContaining(blocks, cursor)
	switch {
	case len(blocks) == 0:
		p.h.Toast(plugin.ToastInfo, "No diagram here yet — pick one to insert")
		p.pickInsertAndOpen()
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
		pic := &picture{diagram: mermaid.Parse(b.Body(lines))}
		items[i] = plugin.PickItem{
			Label: fmt.Sprintf("Diagram %d", i+1), Detail: describe(pic), Hint: fmt.Sprintf("line %d", b.Start+1),
			Icon: icons.Diagram, HasIcon: true, Data: b,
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

const (
	optionKeysHint = "keys_hint_seen"
	keysHint       = "Letter keys are commands here"
)

func (p *Plugin) firstTimeHint() {
	if p.h.Memory().Bool(optionKeysHint, false) {
		return
	}
	p.h.SetStatusMessage(keysHint)
	p.hinting = true
	p.h.Remember(optionKeysHint, true)
}

func (p *Plugin) endHint() {
	if p.hinting {
		p.hinting = false
		p.h.SetStatusMessage("")
	}
}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{
		Key: optionPreviews, Label: "Diagrams in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Render mermaid blocks inline while writing.",
	}, plugin.OptionSpec{
		Key: optionFoldSource, Label: "Fold diagram text in Write", Kind: plugin.OptionBool, Default: true,
		Description: "Fold mermaid source behind the diagram (move cursor in or unfold to edit).",
	})
}

func (p *Plugin) readOptions() {
	p.previews = true
	p.previews = p.h.Options().Bool(optionPreviews, p.previews)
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

const mirrorPrefix = ID + ".write."

func (p *Plugin) mirrorInsertCommands() {
	for _, c := range p.h.Commands() {
		id := mirrorPrefix + c.ID
		if c.Hidden || c.Scope != plugin.ScopeEditor || !strings.HasPrefix(c.Title, "Insert ") {
			continue
		}
		if p.mirrored[id] {
			continue
		}
		p.mirrored[id] = true
		original := c.ID
		p.h.AddCommand(plugin.Command{
			ID: id, Title: c.Title, Category: c.Category, Keywords: c.Keywords, Scope: plugin.ScopeView, View: viewID,
			Run: func() { p.insertFromWrite(original) },
		})
	}
}

func (p *Plugin) insertFromWrite(command string) {
	v := p.activeView()
	if v == nil {
		return
	}
	v.commitEditor()
	d, fence := v.doc, v.block.End
	p.h.CloseView(d)
	below, err := lineBelow(d, fence)
	if err != nil {
		p.report(AppName, err)
		return
	}
	d.Buffer().MoveTo(below, false)
	p.h.RevealPosition(d, below)
	p.h.Post(func() { p.h.RunCommand(command) })
}
