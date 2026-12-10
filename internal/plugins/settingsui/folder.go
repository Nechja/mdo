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
	folderCommand         = "settingsui.folder"
	folderSettingsCommand = "settingsui.folder-settings"
	folderQuickCommand    = "settingsui.folder-quick"
	backupCommand         = "git.setup-backup"
	turnOffBackupCommand  = "git.turn-off-backup"
	backUpNowCommand      = "git.back-up-now"
)

func (p *Plugin) openFolder() {
	p.open()
	if p.dialog != nil {
		p.dialog.showPageRows(pageFolder)
	}
}

func folderKept(h plugin.Host) bool {
	if homeFolder(h) {
		return false
	}
	info, err := h.FS().Stat(path.Join(h.VaultRoot(), settings.FolderFile))
	return err == nil && !info.IsDir()
}

func homeFolder(h plugin.Host) bool { return settings.HomeLike(h.VaultRoot(), h.Getenv) }

func canSetUp(h plugin.Host) bool { return !folderKept(h) && plugin.CanKeepFolderSettings(h) }

func setUpUnavailable(h plugin.Host) string {
	switch {
	case homeFolder(h):
		return homeRefusal
	case folderKept(h):
		return "This folder is set up: the settings below are kept in its .mdo file."
	case !plugin.FolderWritable(h):
		return "MDO cannot write to this folder, so its settings stay in your own settings file."
	}
	return "This folder is part of a code project, so its settings stay in your own settings file. Keep your notes in a folder of their own to set one up."
}

func homeShort(h plugin.Host, dir string) string {
	if home := strings.TrimSuffix(h.Getenv("HOME"), "/"); home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + dir[len(home):]
	}
	return dir
}

const homeRefusal = "Pick a notes folder, not your whole home folder: open the folder that has your notes and set it up there."

func (d *dialog) addFolderRows(add func(title string, r *row)) {
	add(pageFolder, &row{kind: rowInfo, label: "Folder", help: "The folder mdo opened. Settings on this page belong to it.",
		text: func() string { return homeShort(d.h, d.h.VaultRoot()) }})
	add(pageFolder, &row{kind: rowInfo, label: "Saved in", help: "Where the settings on this page are kept. Your theme, editor, spelling and autosave stay in your own settings file.",
		text: d.folderSavedIn})
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Set Up This Folder"), help: setUpHelp(d.h),
		unavailable: setUpUnavailable(d.h),
		enabled:     func() bool { return canSetUp(d.h) },
		run:         d.setUpFolder})
	d.addHistoryRows(add)
}

func (d *dialog) folderSavedIn() string {
	if folderKept(d.h) {
		return ".mdo in this folder"
	}
	return "your settings file, for every folder"
}

type folderSuggestion struct {
	daily         dailyguess.Guess
	hasDaily      bool
	templates     string
	dailyTemplate string
}

func suggest(h plugin.Host) folderSuggestion {
	var s folderSuggestion
	var files []string
	for _, file := range h.Files() {
		if rel := h.RelPath(file); !strings.HasPrefix(rel, "/") {
			files = append(files, rel)
			if top, _, nested := strings.Cut(rel, "/"); nested && s.templates == "" && strings.EqualFold(top, settings.DefaultTemplatesFolder) {
				s.templates = top
			}
		}
	}
	s.daily, s.hasDaily = dailyguess.Find(files)
	for _, rel := range files {
		if s.templates != "" && strings.EqualFold(rel, s.templates+"/Daily.md") {
			s.dailyTemplate = rel
		}
	}
	return s
}

func (s folderSuggestion) found() []string {
	var found []string
	if s.hasDaily {
		found = append(found, "daily notes in "+folderLabel(s.daily.Folder)+" ("+s.daily.Format+")")
	}
	if s.templates != "" {
		found = append(found, "templates in "+s.templates+"/")
	}
	if s.dailyTemplate != "" {
		found = append(found, "the daily template "+s.dailyTemplate)
	}
	return found
}

func setUpHelp(h plugin.Host) string {
	text := "Keep the settings below in a .mdo file here, so this folder opens the same way every time."
	if found := suggest(h).found(); len(found) > 0 {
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

func setUpFolder(h plugin.Host) error {
	s := suggest(h)
	folder := settings.FolderOf(h.Settings())
	if s.hasDaily {
		folder[settings.FolderDaily], folder[settings.FolderDailyDate] = s.daily.Folder, s.daily.Format
	}
	if s.templates != "" && folder[settings.FolderTemplates] == "" {
		folder[settings.FolderTemplates] = s.templates
	}
	if s.dailyTemplate != "" && folder[settings.FolderDailyNote] == "" {
		folder[settings.FolderDailyNote] = s.dailyTemplate
	}
	file := path.Join(h.VaultRoot(), settings.FolderFile)
	if err := h.FS().WriteFile(file, []byte(folder.TOML())); err != nil {
		h.Toast(plugin.ToastError, "Could not write "+settings.FolderFile+": "+plugin.ErrorReason(err))
		return nil
	}
	err := h.UpdateSettings(func(st *settings.Settings) { *st = folder.Apply(*st) })
	if err == nil {
		h.SetStatusMessage("This folder is set up; its settings are kept in .mdo")
	}
	return err
}

func (d *dialog) setUpFolder() {
	if !canSetUp(d.h) {
		return
	}
	d.fail(setUpFolder(d.h))
}

func (p *Plugin) setUpFromWelcome() {
	if !canSetUp(p.h) {
		p.openFolder()
		return
	}
	message := "Keep this folder's settings in a .mdo file here?"
	if found := suggest(p.h).found(); len(found) > 0 {
		message = strings.Join(found, ", ")
		message = strings.ToUpper(message[:1]) + message[1:]
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Set Up This Folder",
		Message: message,
		Buttons: []plugin.Button{{Label: "Set Up", Default: true}, {Label: "Cancel"}},
		OnChoice: func(choice int) {
			if choice == 0 {
				if err := setUpFolder(p.h); err != nil {
					p.h.Toast(plugin.ToastError, "Could not save the settings: "+plugin.ErrorReason(err))
				}
			}
		},
	})
}

func (d *dialog) orderFolderPage(at int) {
	const (
		thisFolder = iota
		folderField
		everyFolder
		versions
	)
	rank := func(r *row) int {
		switch {
		case r.versions != notVersions:
			return versions*10 + int(r.versions)
		case r.kind == rowField && settings.FolderKeyFor(r.field.key) != "":
			return folderField
		case r.kind == rowField || r.kind == rowHeader:
			return everyFolder
		}
		return thisFolder
	}
	rows := d.pages[at].rows
	slices.SortStableFunc(rows, func(a, b *row) int { return rank(a) - rank(b) })
	var ordered []*row
	for i, r := range rows {
		if i == 0 || rank(rows[i-1])/10 == versions || rank(r) == rank(rows[i-1]) {
			ordered = append(ordered, r)
			continue
		}
		switch {
		case rank(r) == everyFolder:
			ordered = append(ordered, &row{kind: rowHeader, page: at, label: "For every folder"})
		case rank(r)/10 == versions:
			ordered = append(ordered, &row{kind: rowHeader, page: at, label: versionsHeader})
		}
		ordered = append(ordered, r)
	}
	d.pages[at].rows = ordered
}

func (d *dialog) commandTitleOf(id string) string {
	for _, c := range d.h.Commands() {
		if c.ID == id {
			return c.Title
		}
	}
	return ""
}
