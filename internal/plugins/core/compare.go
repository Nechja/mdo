package core

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

const (
	compareSaved    = "compare.saved"
	comparePrevious = "compare.previous"
	compareNote     = "compare.note"
)

func (p *Plugin) registerCompare() {
	p.h.AddCommand(plugin.Command{
		ID: compareSaved, Title: "Compare with Saved Version", Category: "Edit",
		Keywords: []string{"compare", "changes", "what changed", "diff", "unsaved", "track changes"}, Enabled: p.hasSavedDocument, Run: p.compareWithSaved,
	})
	p.h.AddCommand(plugin.Command{
		ID: compareNote, Title: "Compare with Another Note…", Category: "Edit",
		Keywords: []string{"compare", "diff", "other note", "two notes", "difference"}, Enabled: p.hasSavedDocument, Run: p.compareWithNote,
	})
	p.h.AddMenuItems(plugin.MenuEdit, 50, plugin.Submenu("Compare", items(compareSaved, comparePrevious, compareNote)...))
}

func (p *Plugin) hasSavedDocument() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && d.Path() != "" && p.h.VirtualKey(d) == ""
}

func (p *Plugin) compareWithSaved() {
	d := p.h.ActiveDocument()
	if !p.hasSavedDocument() {
		p.h.Toast(plugin.ToastInfo, "Save the note first: there is no saved version to compare with yet.")
		return
	}
	if !d.Modified() {
		p.h.Toast(plugin.ToastInfo, d.Name()+" has no unsaved changes.")
		return
	}
	data, err := p.h.FS().ReadFile(d.Path())
	if err != nil {
		p.fail("Compare", err)
		return
	}
	p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: "Saved", AfterLabel: "Now", Before: string(data), Doc: d, Restore: true})
}

func (p *Plugin) compareWithNote() {
	d := p.h.ActiveDocument()
	if !p.hasSavedDocument() {
		p.h.Toast(plugin.ToastInfo, "Open a note to compare first.")
		return
	}
	icons := p.h.Icons()
	picker := p.h.Pick(plugin.PickOptions{
		Title:       "Compare " + d.Name() + " with",
		Placeholder: "Search notes by name",
		EmptyText:   "No other notes",
		Preview:     p.previewFile,
		Bonus:       p.quickOpenBonus,
		OnAccept: func(item plugin.PickItem) {
			p.compareNotes(d, item.Data.(string))
		},
	})
	picker.SetBusy(true)
	p.h.FilesAsync(func(files []string) {
		var items []plugin.PickItem
		for _, file := range files {
			if file == d.Path() || !textFile(file) {
				continue
			}
			items = append(items, plugin.PickItem{Label: p.h.RelPath(file), Icon: icons.ForFile(file), HasIcon: true, Data: file})
		}
		picker.SetItems(items)
		picker.SetBusy(false)
	})
}

func textFile(file string) bool {
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".pdf", ".bmp", ".ico"} {
		if strings.HasSuffix(strings.ToLower(file), ext) {
			return false
		}
	}
	return true
}

func (p *Plugin) compareNotes(d plugin.Document, other string) {
	data, err := p.h.FS().ReadFile(other)
	if err != nil {
		p.fail("Compare", err)
		return
	}
	name := p.h.RelPath(other)
	p.h.OpenCompare(plugin.CompareRequest{
		Title: d.Name(), BeforeLabel: name, AfterLabel: d.Name(),
		Before: string(data), After: d.Buffer().Text(),
		OnOpenLine: func(line int) {
			p.h.ActivateDocument(d)
			p.h.RevealPosition(d, buffer.Pos{Line: line})
		},
	})
}
