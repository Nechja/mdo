package core

import (
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/core/vault"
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
		Keywords: []string{"compare", "what changed today", "changes", "diff", "earlier", "start of today"}, Enabled: p.canPickNote, Run: p.inANote("Compare which note with earlier today?", p.compareWithEarlier),
	})
	p.h.AddCommand(plugin.Command{
		ID: compareNote, Title: "Compare with Another Note…", Category: "Edit",
		Keywords: []string{"compare", "diff", "other note", "two notes", "difference", "merge", "file", "another file"}, Enabled: p.canPickNote, Run: p.inANote("Compare which note?", p.compareWithNote),
	})
	p.h.AddMenuItems(plugin.MenuEdit, 50, plugin.Submenu("Compare", append(items(compareSaved, compareEarlier, comparePrevious, compareNote), gitCompareItem(p.h))...))
}

func (p *Plugin) hasSavedDocument() bool {
	d := p.h.ActiveDocument()
	return d != nil && !d.Untitled() && d.Path() != "" && p.h.VirtualKey(d) == ""
}

func (p *Plugin) canPickNote() bool {
	return p.hasSavedDocument() || p.h.ActiveDocument() == nil && p.h.VaultRoot() != ""
}

func (p *Plugin) inANote(title string, run func()) func() {
	return func() {
		if p.hasSavedDocument() {
			run()
			return
		}
		p.pickNote(title, run)
	}
}

func (p *Plugin) pickNote(title string, then func()) {
	icons := p.h.Icons()
	var recent []plugin.PickItem
	seen := map[string]bool{}
	for _, file := range p.h.RecentFiles() {
		if _, err := p.h.FS().Stat(file); err == nil && vault.IsNote(file) && !seen[file] {
			seen[file] = true
			recent = append(recent, plugin.PickItem{Label: p.h.RelPath(file), Section: "Recent", Icon: icons.ForFile(file), HasIcon: true, Data: file})
		}
	}
	picker := p.h.Pick(plugin.PickOptions{
		Title: title, Placeholder: "Search notes by name", Items: recent, EmptyText: "No notes here",
		Preview: p.previewFile, Bonus: p.quickOpenBonus,
		OnAccept: func(item plugin.PickItem) {
			if _, err := p.h.OpenDocument(item.Data.(string)); err != nil {
				p.fail("Open", err)
				return
			}
			then()
		},
	})
	picker.SetBusy(true)
	p.h.FilesAsync(func(files []string) {
		items := slices.Clone(recent)
		for _, file := range files {
			if vault.IsNote(file) && !seen[file] {
				items = append(items, plugin.PickItem{Label: p.h.RelPath(file), Section: "Notes", Icon: icons.ForFile(file), HasIcon: true, Data: file})
			}
		}
		picker.SetItems(items)
		picker.SetBusy(false)
	})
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
	var items []plugin.PickItem
	item := func(file, label string) plugin.PickItem {
		return plugin.PickItem{Label: label, Icon: icons.ForFile(file), HasIcon: true, Data: file}
	}
	var picker plugin.Picker
	picker = p.h.Pick(plugin.PickOptions{
		Title:       "Compare " + d.Name() + " with",
		Placeholder: "Search notes by name, or type a path such as ~/Documents/old.md",
		EmptyText:   "No other notes",
		Preview:     p.previewFile,
		Bonus:       p.quickOpenBonus,
		Actions: []plugin.PickAction{{Label: "Browse…", Detail: "a file anywhere on this computer", Run: func() {
			p.browseToCompare(d)
		}}},
		OnQuery: func(query string, picker plugin.Picker) {
			if file, ok := p.typedPath(query); ok && file != d.Path() {
				picker.SetItems(append([]plugin.PickItem{item(file, "Compare with "+p.shownPath(file))}, items...))
				return
			}
			picker.SetItems(items)
		},
		OnAccept: func(item plugin.PickItem) {
			p.compareNotes(d, item.Data.(string))
		},
	})
	picker.SetBusy(true)
	p.h.FilesAsync(func(files []string) {
		var others []string
		for _, file := range files {
			if file != d.Path() && textFile(file) {
				others = append(others, file)
			}
		}
		for _, file := range p.likelyComparisons(d.Path(), others) {
			items = append(items, item(file, p.h.RelPath(file)))
		}
		picker.SetItems(items)
		picker.SetBusy(false)
	})
}

func (p *Plugin) browseToCompare(d plugin.Document) {
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Compare " + d.Name() + " with",
		Label:       "Path of a file, inside this folder or anywhere else. Tab completes.",
		Placeholder: "~/Documents/old.md",
		Complete:    p.completeAnyPath,
		Validate: func(value string) string {
			if _, ok := p.typedPath(value); !ok {
				return "No such file"
			}
			return ""
		},
		OnAccept: func(value string) {
			if file, ok := p.typedPath(value); ok {
				p.compareNotes(d, file)
			}
		},
	})
}

func (p *Plugin) expandPath(value string) string {
	value = strings.TrimSpace(value)
	if rest, ok := strings.CutPrefix(value, "~"); ok && (rest == "" || strings.HasPrefix(rest, "/")) {
		if home := strings.TrimSuffix(p.h.Getenv("HOME"), "/"); home != "" {
			return path.Clean(home + rest)
		}
	}
	return p.absolute(value)
}

func (p *Plugin) typedPath(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if !strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "~") && !strings.HasPrefix(value, ".") && !strings.Contains(value, "/") {
		return "", false
	}
	file := p.expandPath(value)
	info, err := p.h.FS().Stat(file)
	return file, err == nil && !info.IsDir() && textFile(file)
}

func (p *Plugin) shownPath(file string) string {
	if root := p.h.VaultRoot(); root != "" && strings.HasPrefix(file, root+"/") {
		return p.h.RelPath(file)
	}
	if home := strings.TrimSuffix(p.h.Getenv("HOME"), "/"); home != "" && strings.HasPrefix(file, home+"/") {
		return "~" + file[len(home):]
	}
	return file
}

func (p *Plugin) completeAnyPath(value string) []string {
	dir, prefix := path.Split(value)
	entries, err := p.h.ListDir(p.expandPath(dir))
	if dir == "" {
		entries, err = p.h.ListDir(p.h.VaultRoot())
	}
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(strings.ToLower(e.Name), strings.ToLower(prefix)) {
			continue
		}
		candidate := dir + e.Name
		if e.IsDir {
			candidate += "/"
		}
		out = append(out, candidate)
	}
	return out
}

const similarPrefix = 4

func nameSimilarity(a, b string) int {
	a, b = strings.TrimSuffix(path.Base(a), path.Ext(a)), strings.TrimSuffix(path.Base(b), path.Ext(b))
	shared := 0
	theirs := words(b)
	for _, w := range words(a) {
		if len([]rune(w)) >= 3 && slices.Contains(theirs, w) {
			shared++
		}
	}
	prefix := 0
	ra, rb := []rune(strings.ToLower(a)), []rune(strings.ToLower(b))
	for prefix < len(ra) && prefix < len(rb) && ra[prefix] == rb[prefix] {
		prefix++
	}
	if shared == 0 && prefix < similarPrefix {
		return 0
	}
	return shared*similarPrefix + prefix
}

func (p *Plugin) likelyComparisons(current string, files []string) []string {
	type candidate struct {
		file      string
		similar   int
		sameDir   bool
		changedAt time.Time
	}
	list := make([]candidate, len(files))
	for i, file := range files {
		list[i] = candidate{file: file, similar: nameSimilarity(current, file), sameDir: path.Dir(file) == path.Dir(current)}
		if info, err := p.h.FS().Stat(file); err == nil {
			list[i].changedAt = info.ModTime()
		}
	}
	slices.SortStableFunc(list, func(a, b candidate) int {
		switch {
		case a.similar != b.similar:
			return b.similar - a.similar
		case a.sameDir != b.sameDir:
			if a.sameDir {
				return -1
			}
			return 1
		}
		return b.changedAt.Compare(a.changedAt)
	})
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.file
	}
	return out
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
	name := p.shownPath(other)
	p.h.OpenCompare(plugin.CompareRequest{
		Title: d.Name(), BeforeLabel: name, AfterLabel: d.Name(),
		Before: string(data), Doc: d, UseLabel: "use this",
	})
}

const gitCompareBranch = "git.compare-branch"

func gitCompareItem(h plugin.Host) plugin.MenuItem {
	return plugin.MenuItem{Command: gitCompareBranch, Visible: func() bool { return h.CommandEnabled(gitCompareBranch) }}
}
