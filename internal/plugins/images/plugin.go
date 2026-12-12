package images

import (
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	ID            = "images"
	insertCommand = ID + ".insert"
	viewCommand   = ID + ".view"
	category      = "Images"
)

type Plugin struct {
	h          plugin.Host
	getenv     func(string) string
	loads      map[string]*load
	epoch      uint64
	generation uint64
	preview    map[int]*docPreview
	pngs       map[uint32][]byte
	pngBytes   int
	figure     *figureRequest
}

func New() *Plugin {
	return &Plugin{loads: map[string]*load{}, preview: map[int]*docPreview{}, pngs: map[uint32][]byte{}}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Images", Description: "Shows linked pictures in Write and adds images to notes"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	if p.getenv == nil {
		p.getenv = h.Getenv
	}
	h.AddCommand(plugin.Command{
		ID: insertCommand, Title: "Insert Image from File…", Category: category, Scope: plugin.ScopeEditor,
		Keywords: []string{"picture", "photo", "embed image", "screenshot"},
		Enabled:  func() bool { return p.writable() != nil },
		Run:      func() { p.figure = nil; p.insertImage() },
	})
	h.AddCommand(plugin.Command{
		ID: viewCommand, Title: "View Image", Category: category, Scope: plugin.ScopeEditor,
		Enabled: func() bool { _, ok := p.imageUnderCursor(); return ok },
		Run:     p.viewImageUnderCursor,
	})
	h.AddMenuItems(plugin.MenuInsert, 20, plugin.MenuItem{Command: insertCommand, Title: "Image from File…"})
	p.registerFigures()
	h.AddContextMenu(plugin.ContextEditor, p.contextItems)
	h.AddDecorator(p.decorate)
	h.AddDocumentListener(p.documentEvent)
	h.AddVaultListener(p.recheckAll)
	h.AddThemeListener(func(*theme.Theme) { p.epoch++ })
	h.AddPasteInterceptor(p.paste)
	p.watch()
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	if e.Doc == nil {
		return
	}
	switch e.Kind {
	case plugin.DocumentClosed:
		delete(p.preview, e.Doc.ID())
	case plugin.DocumentSaved, plugin.DocumentRenamed, plugin.DocumentActivated:
		p.recheckAll()
	}
}

func (p *Plugin) contextItems(ctx plugin.ContextInfo) []plugin.MenuItem {
	if ctx.Doc == nil {
		return nil
	}
	if _, ok := p.imageAt(ctx.Doc, ctx.Pos.Line); !ok {
		return nil
	}
	return []plugin.MenuItem{plugin.CommandItem(viewCommand)}
}

func (p *Plugin) ascii() bool { return p.h.Icons().Kind() == icons.KindASCII }

func (p *Plugin) colourless() bool {
	_, mono := p.h.ColorDepth()
	return mono
}

func (p *Plugin) writable() plugin.Document {
	d := p.h.ActiveDocument()
	if d == nil || p.h.ActiveViewID(d) != "" || d.Markdown() == nil || !d.Markdown().IsMarkdown() {
		return nil
	}
	return d
}
