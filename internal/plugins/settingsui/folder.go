package settingsui

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/dailyguess"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	folderCommand = "settingsui.folder"
	backupCommand = "git.setup-backup"
)

func (p *Plugin) openFolder() {
	p.open()
	if p.dialog != nil {
		p.dialog.showPage(pageFolder)
	}
}

func folderKept(h plugin.Host) bool {
	info, err := h.FS().Stat(path.Join(h.VaultRoot(), settings.FolderFile))
	return err == nil && !info.IsDir()
}

func homeShort(h plugin.Host, dir string) string {
	if home := strings.TrimSuffix(h.Getenv("HOME"), "/"); home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

func (d *dialog) addFolderRows(add func(title string, r *row)) {
	add(pageFolder, &row{kind: rowInfo, label: "Folder", help: "The folder mdo opened. Settings on this page belong to it.",
		text: func() string { return homeShort(d.h, d.h.VaultRoot()) }})
	add(pageFolder, &row{kind: rowInfo, label: "Saved in", help: "Where the settings on this page are kept. Your theme, editor, spelling and autosave stay in your own settings file.",
		text: d.folderSavedIn})
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Set Up This Folder"), help: d.setUpHelp(),
		unavailable: "This folder is set up: the settings below are kept in its .mdo file.",
		enabled:     func() bool { return !folderKept(d.h) },
		run:         d.setUpFolder})
	if title := d.commandTitleOf(backupCommand); title != "" {
		add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label(title), help: "Keep earlier versions of the notes in this folder with git.",
			run: func() { d.leaveAndRun(backupCommand) }})
	}
}

func (d *dialog) folderSavedIn() string {
	if folderKept(d.h) {
		return ".mdo in this folder"
	}
	return "your settings file, for every folder"
}

type folderSuggestion struct {
	daily     dailyguess.Guess
	hasDaily  bool
	templates string
}

func (d *dialog) suggest() folderSuggestion {
	var s folderSuggestion
	var files []string
	for _, file := range d.h.Files() {
		if rel := d.h.RelPath(file); !strings.HasPrefix(rel, "/") {
			files = append(files, rel)
			if top, _, nested := strings.Cut(rel, "/"); nested && s.templates == "" && strings.EqualFold(top, settings.DefaultTemplatesFolder) {
				s.templates = top
			}
		}
	}
	s.daily, s.hasDaily = dailyguess.Find(files)
	return s
}

func (d *dialog) setUpHelp() string {
	s := d.suggest()
	var found []string
	if s.hasDaily {
		found = append(found, "daily notes in "+folderLabel(s.daily.Folder)+" ("+s.daily.Format+")")
	}
	if s.templates != "" {
		found = append(found, "templates in "+s.templates+"/")
	}
	text := "Keep the settings below in a .mdo file here, so this folder opens the same way every time."
	if len(found) > 0 {
		text += " Found " + strings.Join(found, " and ") + "."
	}
	return text
}

func folderLabel(folder string) string {
	if folder == "" {
		return "the top folder"
	}
	return folder + "/"
}

func (d *dialog) setUpFolder() {
	s := d.suggest()
	folder := settings.FolderOf(d.h.Settings())
	if s.hasDaily {
		folder[settings.FolderDaily], folder[settings.FolderDailyDate] = s.daily.Folder, s.daily.Format
	}
	if s.templates != "" && folder[settings.FolderTemplates] == "" {
		folder[settings.FolderTemplates] = s.templates
	}
	file := path.Join(d.h.VaultRoot(), settings.FolderFile)
	if err := d.h.FS().WriteFile(file, []byte(folder.TOML())); err != nil {
		d.h.Toast(plugin.ToastError, "Could not write "+settings.FolderFile+": "+plugin.ErrorReason(err))
		return
	}
	d.fail(d.h.UpdateSettings(func(st *settings.Settings) { *st = folder.Apply(*st) }))
	d.h.SetStatusMessage("This folder is set up; its settings are kept in .mdo")
}

func (d *dialog) orderFolderPage(at int) {
	rank := func(r *row) int {
		switch {
		case r.kind == rowField && settings.FolderKeyFor(r.field.key) != "":
			return 1
		case r.kind == rowField || r.kind == rowHeader:
			return 3
		}
		return 0
	}
	rows := d.pages[at].rows
	slices.SortStableFunc(rows, func(a, b *row) int { return rank(a) - rank(b) })
	for i, r := range rows {
		if rank(r) == 3 {
			d.pages[at].rows = append(rows[:i:i], append([]*row{{kind: rowHeader, page: at, label: "For every folder"}}, rows[i:]...)...)
			return
		}
	}
}

func (d *dialog) commandTitleOf(id string) string {
	for _, c := range d.h.Commands() {
		if c.ID == id {
			return c.Title
		}
	}
	return ""
}
