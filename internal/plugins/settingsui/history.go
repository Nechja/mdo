package settingsui

import (
	"strconv"

	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

type versionsOrder int

const (
	notVersions versionsOrder = iota
	versionsSummary
	versionsSwitch
	versionsHistoryButton
	versionsBackupButton
	versionsBackupOption
)

const versionsHeader = "Earlier versions & backup"

var fieldVersions = map[string]versionsOrder{"history.enabled": versionsSwitch}

const backupUnavailable = "Not available here: this folder is already backed up, git is missing, or the folder is part of a code repository with its own history."

func (d *dialog) addHistoryRows(add func(title string, r *row)) {
	add(pageFolder, &row{kind: rowInfo, label: "Version history",
		help: "MDO keeps a copy of a note each time you save it, outside this folder. " + history.Retention() + " Edit: Compare with Previous Version… shows them.",
		text: d.historyState, versions: versionsSummary})
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Open History Folder"), help: "Show the folder where MDO keeps earlier versions of your notes.",
		unavailable: "Version history has no folder here.",
		enabled:     func() bool { return d.h.LocalHistoryDir() != "" },
		run:         d.openHistoryFolder, versions: versionsHistoryButton})
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Clear History for This Folder…"), help: "Delete the earlier versions MDO kept of the notes in this folder. Your notes stay as they are.",
		unavailable: "Version history has no folder here.",
		enabled:     func() bool { return d.h.LocalHistoryDir() != "" },
		run:         d.clearHistory, versions: versionsHistoryButton})
	if title := d.commandTitleOf(backupCommand); title != "" {
		add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label(title), help: "Also back up the notes in this folder with git. MDO keeps earlier versions either way.",
			unavailable: backupUnavailable,
			enabled:     func() bool { return d.h.CommandEnabled(backupCommand) },
			run:         func() { d.leaveAndRun(backupCommand) }, versions: versionsBackupButton})
	}
}

func (d *dialog) historyState() string {
	if !d.h.KeepsVersions() {
		return "Off"
	}
	return "On · " + history.Summary()
}

func (d *dialog) openHistoryFolder() {
	dir := d.h.LocalHistoryDir()
	if err := d.h.Opener().Open(dir); err != nil {
		d.h.Toast(plugin.ToastError, "Could not open "+homeShort(d.h, dir)+": "+plugin.ErrorReason(err))
	}
}

func (d *dialog) clearHistory() {
	root := d.h.VaultRoot()
	d.h.Confirm(plugin.ConfirmOptions{
		Title: "Clear History for This Folder", Message: "Delete the earlier versions MDO kept of the notes in " + homeShort(d.h, root) + "? Your notes stay as they are.",
		Buttons: []plugin.Button{{Label: "Clear", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			n := d.h.ClearLocalVersions(root)
			text := "Cleared the earlier versions of 1 note."
			if n != 1 {
				text = "Cleared the earlier versions of " + strconv.Itoa(n) + " notes."
			}
			d.h.Toast(plugin.ToastSuccess, text)
		},
	})
}
