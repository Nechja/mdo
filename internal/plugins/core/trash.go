package core

import (
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"

	"mdoffice/internal/plugin"
)

const trashFolder = ".trash"

func (p *Plugin) trashRoot() string { return path.Join(p.h.VaultRoot(), trashFolder) }

func (p *Plugin) inVault(file string) bool {
	return strings.HasPrefix(file, p.h.VaultRoot()+"/") && !p.inTrash(file)
}

func (p *Plugin) inTrash(file string) bool {
	return strings.HasPrefix(file, p.trashRoot()+"/")
}

func (p *Plugin) moveToTrash(target string) error {
	if !p.inVault(target) {
		return p.h.DeletePath(target)
	}
	fsys := p.h.FS()
	root := p.h.VaultRoot()
	err := fsys.Walk(target, func(file string, info fs.FileInfo) error {
		if info.IsDir() {
			return nil
		}
		data, err := fsys.ReadFile(file)
		if err != nil {
			return err
		}
		dest := path.Join(p.trashRoot(), strings.TrimPrefix(file, root+"/"))
		if err := fsys.MkdirAll(path.Dir(dest)); err != nil {
			return err
		}
		return fsys.WriteFile(dest, data)
	})
	if err != nil {
		return err
	}
	return p.h.DeletePath(target)
}

type trashed struct {
	file     string
	original string
	when     time.Time
}

func (p *Plugin) trashedFiles() []trashed {
	var out []trashed
	root := p.trashRoot()
	_ = p.h.FS().Walk(root, func(file string, info fs.FileInfo) error {
		if info.IsDir() {
			return nil
		}
		out = append(out, trashed{file: file, original: path.Join(p.h.VaultRoot(), strings.TrimPrefix(file, root+"/")), when: info.ModTime()})
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].when.After(out[j].when) })
	return out
}

func (p *Plugin) restoreFromTrash() {
	files := p.trashedFiles()
	if len(files) == 0 {
		p.h.Toast(plugin.ToastInfo, "The trash is empty")
		return
	}
	icons := p.h.Icons()
	items := make([]plugin.PickItem, len(files))
	for i, f := range files {
		items[i] = plugin.PickItem{
			Label: p.h.RelPath(f.original), Detail: "deleted " + f.when.Format("Jan 2 15:04"),
			Icon: icons.ForFile(f.original), HasIcon: true, Data: f,
		}
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Restore from Trash", Placeholder: "Search deleted files", Items: items,
		EmptyText: "No matching deleted files",
		OnAccept:  func(item plugin.PickItem) { p.restore(item.Data.(trashed)) },
	})
}

func (p *Plugin) restore(f trashed) {
	name := p.h.RelPath(f.original)
	if _, err := p.h.FS().Stat(f.original); err == nil {
		p.h.Toast(plugin.ToastWarn, name+" already exists. Rename it first, then restore.")
		return
	}
	if _, err := p.h.RenamePath(f.file, f.original); err != nil {
		p.fail("Restore", err)
		return
	}
	p.tree.refresh()
	if _, err := p.h.OpenDocument(f.original); err != nil {
		p.fail("Open", err)
		return
	}
	p.h.Toast(plugin.ToastSuccess, "Restored "+name)
}
