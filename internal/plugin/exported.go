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

func ToastExported(h Host, level ToastLevel, message, target string) {
	h.ToastWithAction(level, message, ToastAction{Label: "Open or Copy Path", Run: func() { pickExported(h, target) }})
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
				h.CopyText(filepath.FromSlash(target))
				h.SetStatusMessage("Copied the path of " + path.Base(target))
				return
			}
			openExported(h, filepath.FromSlash(opened))
		},
	})
}

func openExported(h Host, target string) {
	open := h.Opener().Open
	Async(h, func() (struct{}, error) { return struct{}{}, open(target) }, func(_ struct{}, err error) {
		if err != nil {
			h.Toast(ToastError, "Could not open "+DisplayPath(target)+": "+ErrorReason(err))
			return
		}
		h.SetStatusMessage("Opened " + filepath.Base(target))
	})
}
