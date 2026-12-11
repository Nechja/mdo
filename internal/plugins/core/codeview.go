package core

import (
	"slices"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

const (
	openAsCodeCommand     = "view.open-as-code"
	openAsDocumentCommand = "view.open-as-document"
	codeViewOption        = "code-view"
	codeViewRemembered    = 200
)

func (p *Plugin) registerCodeView() {
	p.codeViews = map[int]string{}
	p.h.AddCommand(plugin.Command{
		ID: openAsCodeCommand, Title: "Open as Code", Category: "View",
		Keywords: []string{"raw", "source", "markdown source", "plain markdown", "syntax", "line numbers"},
		Enabled:  func() bool { return canOpenAsCode(p.h.ActiveDocument()) },
		Run:      func() { p.setCodeView(p.h.ActiveDocument(), true) },
	})
	p.h.AddCommand(plugin.Command{
		ID: openAsDocumentCommand, Title: "Open as Document", Category: "View",
		Keywords: []string{"rendered", "formatted", "write", "back to document"},
		Enabled:  func() bool { return inCodeView(p.h.ActiveDocument()) },
		Run:      func() { p.setCodeView(p.h.ActiveDocument(), false) },
	})
	p.h.AddDocumentOptions(func(d plugin.Document) (plugin.DocumentOptions, bool) {
		return plugin.DocumentOptions{LineNumbers: true}, inCodeView(d)
	})
	p.h.AddDocumentListener(p.followCodeView)
}

func canOpenAsCode(d plugin.Document) bool {
	return d != nil && d.Markdown().IsMarkdown() && markdown.DetectLanguage(d.Path(), "") == markdown.LanguageMarkdown
}

func inCodeView(d plugin.Document) bool {
	return d != nil && d.Markdown().Language() == markdown.LanguageMarkdownSource
}

func (p *Plugin) codeViewItems(d plugin.Document) []plugin.MenuItem {
	switch {
	case canOpenAsCode(d):
		return []plugin.MenuItem{plugin.ActionItem("Open as Code", func() { p.setCodeView(d, true) })}
	case inCodeView(d):
		return []plugin.MenuItem{plugin.ActionItem("Open as Document", func() { p.setCodeView(d, false) })}
	}
	return nil
}

func (p *Plugin) setCodeView(d plugin.Document, on bool) {
	if d == nil || on && !canOpenAsCode(d) || !on && !inCodeView(d) {
		return
	}
	if on && p.h.ActiveViewID(d) != "" {
		p.h.CloseView(d)
	}
	p.applyCodeView(d, on)
	p.rememberCodeView(d.Path(), "", on)
	p.h.Redraw()
}

func (p *Plugin) applyCodeView(d plugin.Document, on bool) {
	lang := markdown.LanguageMarkdown
	if on {
		lang = markdown.LanguageMarkdownSource
	}
	if s, ok := d.(languageSetter); ok {
		s.SetLanguage(lang)
	} else {
		d.Markdown().SetLanguage(lang)
	}
	if on {
		p.codeViews[d.ID()] = d.Path()
	} else {
		delete(p.codeViews, d.ID())
	}
}

func (p *Plugin) rememberedCodeViews() []string {
	return p.h.Memory().Strings(codeViewOption, nil)
}

func (p *Plugin) rememberCodeView(path, previous string, on bool) {
	if path == "" && previous == "" {
		return
	}
	paths := slices.DeleteFunc(slices.Clone(p.rememberedCodeViews()), func(s string) bool { return s == path || s == previous })
	if on && path != "" {
		paths = append(paths, path)
	}
	if len(paths) > codeViewRemembered {
		paths = paths[len(paths)-codeViewRemembered:]
	}
	if !slices.Equal(paths, p.rememberedCodeViews()) {
		p.h.Remember(codeViewOption, paths)
	}
}

func (p *Plugin) followCodeView(e plugin.DocumentEvent) {
	d := e.Doc
	switch e.Kind {
	case plugin.DocumentOpened:
		if d.Path() != "" && canOpenAsCode(d) && slices.Contains(p.rememberedCodeViews(), d.Path()) {
			p.applyCodeView(d, true)
		}
	case plugin.DocumentRenamed:
		previous, tracked := p.codeViews[d.ID()]
		if !tracked {
			return
		}
		delete(p.codeViews, d.ID())
		on := canOpenAsCode(d)
		if on {
			p.applyCodeView(d, true)
		}
		p.rememberCodeView(d.Path(), previous, on)
	case plugin.DocumentClosed:
		delete(p.codeViews, d.ID())
	}
}

func (p *Plugin) syncCodeView(d plugin.Document) {
	if _, tracked := p.codeViews[d.ID()]; tracked && !inCodeView(d) {
		delete(p.codeViews, d.ID())
		p.rememberCodeView(d.Path(), "", false)
	}
}
