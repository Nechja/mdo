package plugin

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"mdoffice/internal/icons"
)

func DisplayPath(target string) string {
	shown := filepath.ToSlash(target)
	home, err := os.UserHomeDir()
	if err != nil {
		return shown
	}
	home = filepath.ToSlash(filepath.Clean(home))
	if home == "" || home == "/" {
		return shown
	}
	if rest, ok := strings.CutPrefix(shown, home+"/"); ok {
		return "~/" + rest
	}
	return shown
}

const (
	sharedLastExport   = "last-export"
	ExportFolderOption = "folder"
	exportPluginID     = "export"
)

func ExportsDir(h Environment) string {
	return path.Join(filepath.ToSlash(h.VaultRoot()), h.Settings().Notes.ExportsDir())
}

func ChosenExportFolder(h Host) string {
	value, _ := h.OptionsOf(exportPluginID).Value(ExportFolderOption)
	folder, _ := value.(string)
	folder = strings.TrimSpace(folder)
	if folder == "" {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && (folder == "~" || strings.HasPrefix(folder, "~/")) {
		folder = filepath.Join(home, strings.TrimPrefix(folder[1:], "/"))
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(h.VaultRoot(), folder)
	}
	folder = filepath.ToSlash(filepath.Clean(folder))
	if info, err := h.FS().Stat(folder); err != nil || !info.IsDir() {
		return ""
	}
	return folder
}

func lastExportSlot(h Host) *string {
	return h.Shared(sharedLastExport, func() any { return new(string) }).(*string)
}

func LastExport(h Host) string { return *lastExportSlot(h) }

func ExportedMessage(target string, warnings []string) (string, ToastLevel) {
	message := "Exported " + path.Base(filepath.ToSlash(target))
	if len(warnings) == 0 {
		return message, ToastSuccess
	}
	return message + " · " + strings.Join(warnings, "; "), ToastWarn
}

func ToastExported(h Host, level ToastLevel, message, target string) {
	*lastExportSlot(h) = target
	h.ToastWithAction(level, message, ToastAction{Label: "Open · Copy Path", Run: func() { pickExported(h, target) }})
}

func pickExported(h Host, target string) {
	items := []PickItem{
		{Label: "Open", Detail: "in the program your system uses for " + path.Ext(target) + " files", Icon: icons.File, HasIcon: true, Data: target},
		{Label: "Show in Folder", Detail: DisplayPath(path.Dir(target)), Icon: icons.Folder, HasIcon: true, Data: path.Dir(target)},
		{Label: "Copy Path", Detail: DisplayPath(target), Icon: icons.Link, HasIcon: true},
	}
	h.Pick(PickOptions{
		Title: "Exported " + path.Base(target), Placeholder: "Open or copy the path", Items: items,
		OnAccept: func(item PickItem) {
			opened, ok := item.Data.(string)
			if !ok {
				CopyExportedPath(h, target)
				return
			}
			OpenExported(h, opened)
		},
	})
}

func CopyExportedPath(h Host, target string) {
	h.CopyText(filepath.FromSlash(target))
	shown := h.RelPath(target)
	if shown == "" || filepath.IsAbs(filepath.FromSlash(shown)) || strings.HasPrefix(shown, "/") || strings.HasPrefix(shown, "..") {
		shown = DisplayPath(target)
	}
	h.SetStatusMessage("Copied " + shown)
}

func OpenExported(h Host, target string) { openExported(h, filepath.FromSlash(target)) }

func openExported(h Host, target string) {
	open := h.Opener().Open
	Async(h, func() (struct{}, error) { return struct{}{}, open(target) }, func(_ struct{}, err error) {
		if err != nil {
			h.Logf("opening %s: %v", target, err)
			h.ToastWithAction(ToastWarn, "Couldn't open "+filepath.Base(target)+" here", ToastAction{Label: "Copy Path", Run: func() { CopyExportedPath(h, target) }})
			return
		}
		h.SetStatusMessage("Opened " + filepath.Base(target))
	})
}
