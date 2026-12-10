package core

import (
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

const (
	compareSaved    = "compare.saved"
	comparePrevious = "compare.previous"
	compareNote     = "compare.note"
	compareEarlier  = "compare.earlier"
)

func (p *Plugin) registerCompare() {
	p.h.AddCommand(plugin.Command{
		ID: compareSaved, Title: "Compare with Saved Version", Category: "Edit",
		Keywords: []string{"compare", "changes", "what changed", "diff", "unsaved", "track changes"}, Enabled: p.hasUnsavedChanges, Run: p.compareWithSaved,
	})
	p.h.AddCommand(plugin.Command{
		ID: compareEarlier, Title: "Compare with Earlier Today…", Category: "Edit",
		Keywords: []string{"compare", "what changed today", "changes", "diff", "earlier", "start of today"}, Enabled: p.hasSavedDocument, Run: p.compareWithEarlier,
	})
	p.h.AddCommand(plugin.Command{
		ID: compareNote, Title: "Compare with Another Note…", Category: "Edit",
		Keywords: []string{"compare", "diff", "other note", "two notes", "difference", "merge"}, Enabled: p.hasSavedDocument, Run: p.compareWithNote,
	})
	p.h.AddMenuItems(plugin.MenuEdit, 50, plugin.Submenu("Compare", append(items(compareSaved, compareEarlier, comparePrevious, compareNote), gitCompareItem(p.h))...))
}

func (p *Plugin) hasSavedDocument() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && d.Path() != "" && p.h.VirtualKey(d) == ""
}

func (p *Plugin) hasUnsavedChanges() bool {
	return p.hasSavedDocument() && p.h.ActiveDocument().Modified()
}

func (p *Plugin) compareWithEarlier() {
	d := p.h.ActiveDocument()
	if !p.hasSavedDocument() {
		p.h.Toast(plugin.ToastInfo, "Open a saved note to see what changed in it.")
		return
	}
	now := time.Now()
	v, ok := startOfToday(p.h.LocalVersions(d.Path()), now)
	if !ok {
		p.h.Toast(plugin.ToastInfo, "MDO has no copy of "+d.Name()+" from earlier today: it keeps one each time the note is saved. Compare with Previous Version… lists older days.")
		return
	}
	data, err := p.h.ReadLocalVersion(d.Path(), v)
	if err != nil {
		p.fail("Compare", err)
		return
	}
	if slices.Equal(gitstate.SplitText(data).Lines, gitstate.SplitText(d.Buffer().Bytes()).Lines) {
		p.h.Toast(plugin.ToastInfo, d.Name()+" has not changed today.")
		return
	}
	p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: startOfTodayLabel(now, v.At), AfterLabel: "Now", Before: string(data), Doc: d, Restore: true})
}

func startOfTodayLabel(now, at time.Time) string {
	if sameDay(now, at) {
		return gitstate.VersionTime(now, at)
	}
	return "As of " + gitstate.VersionTime(now, at)
}

func startOfToday(versions []history.Version, now time.Time) (history.Version, bool) {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var before, first history.Version
	var hasBefore, hasToday bool
	for _, v := range versions {
		switch {
		case v.At.Before(today):
			if !hasBefore || v.At.After(before.At) {
				before, hasBefore = v, true
			}
		case !hasToday || v.At.Before(first.At):
			first, hasToday = v, true
		}
	}
	if hasBefore {
		return before, true
	}
	return first, hasToday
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
		Before: string(data), Doc: d, UseLabel: "use this",
	})
}

const gitCompareBranch = "git.compare-branch"

func gitCompareItem(h plugin.Host) plugin.MenuItem {
	return plugin.MenuItem{Command: gitCompareBranch, Visible: func() bool { return h.CommandEnabled(gitCompareBranch) }}
}
