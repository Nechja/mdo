package settingsui

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/dailyguess"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	folderCommand         = "settingsui.folder"
	folderSettingsCommand = "settingsui.folder-settings"
	folderQuickCommand    = "settingsui.folder-quick"
	folderPageCommand     = "settingsui.folder-page"
	keepNotesCommand      = "settingsui.folder-keep-notes"
	keepCodeCommand       = "settingsui.folder-keep-code"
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
	add(pageFolder, &row{kind: rowInfo, label: "Notes or code",
		help:        "Code projects show the language server, trust and line-ending items and keep their settings out of the folder. MDO decides from build files such as go.mod or package.json and from how much of the folder is source code. Press Enter to say: this is a notes folder, or this is a code project.",
		text:        func() string { return folderKindText(d.h) },
		unavailable: "MDO cannot keep a .mdo file here, so it judges this folder from its files.",
		enabled:     func() bool { return canMarkKind(d.h) },
		run:         func() { askKind(d.h, d.fail) }})
	d.addHistoryRows(add)
}

func folderKindText(h plugin.Host) string {
	text := "Notes folder"
	if h.CodeProject() {
		text = "Code project"
	}
	if h.Settings().Notes.FolderKind != "" {
		return text + " (you chose)"
	}
	return text + " (from its files)"
}

var kindChoices = []struct{ label, kind string }{
	{"This Is a Notes Folder", settings.FolderKindNotes},
	{"This Is a Code Project", settings.FolderKindCode},
	{"Decide From the Files", ""},
}

func canMarkKind(h plugin.Host) bool { return !homeFolder(h) && plugin.FolderWritable(h) }

func askKind(h plugin.Host, done func(error)) {
	current := h.Settings().Notes.FolderKind
	var buttons []plugin.Button
	var kinds []string
	for _, c := range kindChoices {
		if c.kind != current {
			buttons = append(buttons, plugin.Button{Label: c.label, Default: len(buttons) == 0})
			kinds = append(kinds, c.kind)
		}
	}
	h.Confirm(plugin.ConfirmOptions{
		Title:   "Notes or Code",
		Message: "This folder is a " + strings.ToLower(folderKindText(h)) + ". The choice is kept in its .mdo file." + sharedNote(h),
		Buttons: append(buttons, plugin.Button{Label: "Cancel"}),
		OnChoice: func(index int) {
			if index >= 0 && index < len(kinds) {
				done(markKind(h, kinds[index]))
			}
		},
	})
}

func markKind(h plugin.Host, kind string) error {
	if !canMarkKind(h) {
		return nil
	}
	if !folderKept(h) {
		if kind == "" {
			return nil
		}
		file := path.Join(h.VaultRoot(), settings.FolderFile)
		if err := h.FS().WriteFile(file, []byte(settings.Folder{settings.FolderKind: kind}.TOML())); err != nil {
			return err
		}
	}
	err := h.UpdateSettings(func(s *settings.Settings) { s.Notes.FolderKind = kind })
	if err == nil {
		h.SetStatusMessage("This folder: " + folderKindText(h))
	}
	return err
}

const sharedRepository = ".mdo will be added to this shared repository, so everyone who works in it gets these settings."

func sharedNote(h plugin.Host) string {
	if folderKept(h) || !h.SharedRepository() {
		return ""
	}
	return "\n" + sharedRepository
}

func (d *dialog) folderSavedIn() string {
	if folderKept(d.h) {
		return ".mdo in this folder"
	}
	if canSetUp(d.h) {
		return "your settings file, until this folder is set up"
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
		}
	}
	s.templates, _ = notetmpl.TemplateFolder(files, settings.DefaultTemplatesFolder, func(rel string) (string, bool) {
		data, err := h.FS().ReadFile(path.Join(h.VaultRoot(), rel))
		return string(data), err == nil
	})
	s.daily, s.hasDaily = dailyguess.Find(files, h.Getenv)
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
		format := s.daily.Format
		if s.daily.Other != "" {
			format += ", or " + s.daily.Other
		}
		found = append(found, "daily notes in "+folderLabel(s.daily.Folder)+" ("+format+")")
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

func setUpFolderReading(h plugin.Host, dailyFormat string) error {
	s := suggest(h)
	if dailyFormat != "" {
		s.daily.Format = dailyFormat
	}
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
	if canSetUp(d.h) {
		confirmSetUp(d.h)
	}
}

func (p *Plugin) setUpFromWelcome() {
	if !canSetUp(p.h) {
		p.openFolder()
		return
	}
	confirmSetUp(p.h)
}

func confirmSetUp(h plugin.Host) {
	message := "Keep this folder's settings in a .mdo file here?"
	if found := suggest(h).found(); len(found) > 0 {
		message = strings.Join(found, ", ")
		message = strings.ToUpper(message[:1]) + message[1:]
	}
	message += sharedNote(h)
	shared := h.SharedRepository()
	formats := []string{""}
	buttons := []plugin.Button{{Label: "Set Up", Default: !shared}}
	if s := suggest(h); s.hasDaily && s.daily.Other != "" {
		formats = []string{s.daily.Format, s.daily.Other}
		buttons = []plugin.Button{{Label: "Set Up (" + s.daily.Format + ")", Default: !shared}, {Label: "Set Up (" + s.daily.Other + ")"}}
	}
	h.Confirm(plugin.ConfirmOptions{
		Title:   "Set Up This Folder",
		Message: message,
		Buttons: append(buttons, plugin.Button{Label: "Cancel", Default: shared}),
		OnChoice: func(choice int) {
			if choice >= 0 && choice < len(formats) {
				if err := setUpFolderReading(h, formats[choice]); err != nil {
					h.Toast(plugin.ToastError, "Could not save the settings: "+plugin.ErrorReason(err))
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
	rows := slices.DeleteFunc(d.pages[at].rows, func(r *row) bool { return d.h.CodeProject() && notesOnly(r) })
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

var notesOnlyKeys = []string{"notes.folder", "notes.template"}

func notesOnly(r *row) bool {
	if r.kind != rowField {
		return false
	}
	return slices.Contains(notesOnlyKeys, r.field.key) || strings.HasPrefix(r.field.key, "plugins.daily.")
}

func (d *dialog) commandTitleOf(id string) string {
	for _, c := range d.h.Commands() {
		if c.ID == id {
			return c.Title
		}
	}
	return ""
}
