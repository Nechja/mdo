package plugin

import (
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

const backUpNowCommand = "git.back-up-now"

func FolderWritable(h Host) bool {
	root := h.VaultRoot()
	if root == "" {
		return false
	}
	info, err := h.FS().Stat(root)
	if err != nil || !info.IsDir() {
		return false
	}
	return ports.CanWrite(h.FS(), root)
}

func CodeFolder(h Host) bool { return h.CodeProject() }

func CanKeepFolderSettings(h Host) bool {
	root := h.VaultRoot()
	if root == "" || settings.HomeLike(root, h.Getenv) || !FolderWritable(h) {
		return false
	}
	return !CodeFolder(h) || h.CommandEnabled(backUpNowCommand)
}

func PlainNotesFolder(h Host) bool {
	return h.VaultRoot() != "" && (!CodeFolder(h) || h.CommandEnabled(backUpNowCommand))
}

func DeveloperItems(h Host) bool {
	if d := h.ActiveDocument(); d != nil && !d.Markdown().IsMarkdown() && d.Markdown().Language() != markdown.LanguageText {
		return true
	}
	return !PlainNotesFolder(h)
}
