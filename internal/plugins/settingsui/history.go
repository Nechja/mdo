package settingsui

import (
	"strconv"

	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

type versionsOrder int

const (
	notVersions versionsOrder = iota
	versionsSwitch
	versionsBackupButton
	versionsBackupOption
	versionsHistoryButton
)

const versionsHeader = "Earlier versions & backup"

const historyEnabledKey = "history.enabled"

var fieldVersions = map[string]versionsOrder{historyEnabledKey: versionsSwitch}

const historyOffLoses = "With it off, text replaced by a reload, a merge, git or another program cannot be brought back, and Undo only works until the note is closed."

func (d *dialog) confirmHistoryOff(turnOff func()) {
	d.h.Confirm(plugin.ConfirmOptions{
		Title: "Turn Off Version History", Message: "Stop keeping earlier versions of your notes? " + historyOffLoses,
		Buttons: []plugin.Button{{Label: "Turn Off", Danger: true}, {Label: "Keep History", Default: true}},
		OnChoice: func(i int) {
			if i == 0 {
				turnOff()
			}
		},
	})
}

const backupUnavailable = "Not available here: this folder is already backed up, git is missing, or the folder is part of a code repository with its own history."

func (d *dialog) addHistoryRows(add func(title string, r *row)) {
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Open History Folder"), help: "Show the folder where MDO keeps earlier versions of your notes. " + history.Retention(),
		unavailable: "Version history has no folder here.",
		enabled:     func() bool { return d.h.LocalHistoryDir() != "" },
		run:         d.openHistoryFolder, versions: versionsHistoryButton})
	add(pageFolder, &row{kind: rowButton, label: d.h.Icons().Label("Clear History for This Folder…"), help: "Delete the earlier versions MDO kept of the notes in this folder, for privacy or space. Your notes stay as they are.",
		unavailable: "Version history has no folder here.",
		enabled:     func() bool { return d.h.LocalHistoryDir() != "" },
		run:         d.clearHistory, versions: versionsHistoryButton})
	if d.commandTitleOf(backupCommand) != "" {
		add(pageFolder, &row{kind: rowInfo, label: "Backup", help: "Also back up the notes in this folder with git. MDO keeps earlier versions either way.",
			unavailable: backupUnavailable,
			enabled:     func() bool { return d.h.CommandEnabled(turnOffBackupCommand) || d.h.CommandEnabled(backupCommand) },
			text:        d.backupState,
			run:         d.toggleBackup, versions: versionsBackupButton})
	}
}

func (d *dialog) backupState() string {
	switch {
	case d.h.CommandEnabled(turnOffBackupCommand) && d.h.CommandEnabled(backUpNowCommand):
		return "On · Turn Off…"
	case d.h.CommandEnabled(turnOffBackupCommand):
		return "Paused · Turn Off…"
	case d.h.CommandEnabled(backupCommand):
		return "Off · Set Up…"
	}
	return "Off"
}

func (d *dialog) toggleBackup() {
	if !d.h.CommandEnabled(turnOffBackupCommand) {
		d.leaveAndRun(backupCommand)
		return
	}
	d.h.Confirm(plugin.ConfirmOptions{
		Title: "Turn Off Backup", Message: "Stop backing up this folder with git? The versions saved so far stay in its history.",
		Buttons: []plugin.Button{{Label: "Turn Off", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(i int) {
			if i == 0 {
				d.h.RunCommand(turnOffBackupCommand)
			}
		},
	})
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
