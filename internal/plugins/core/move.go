package core

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/filename"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerMoveCommands() {
	p.h.AddCommand(plugin.Command{
		ID: "file.rename", Title: "Rename File…", Category: "File",
		Keywords: []string{"rename", "change name", "retitle"}, Enabled: p.canRelocateActive, Run: p.renameActive,
	})
	p.h.AddCommand(plugin.Command{
		ID: "file.move", Title: "Move File…", Category: "File",
		Keywords: []string{"move", "move to folder", "relocate", "file into"}, Enabled: p.canRelocateActive, Run: p.moveActive,
	})
}

func (p *Plugin) canRelocateActive() bool {
	return p.hasSavedDocument() && p.inVault(p.h.ActiveDocument().Path())
}

func (p *Plugin) placeProblem(from, to string) string {
	name := path.Base(to)
	if problem := filename.Unportable(name, "file"); problem != "" {
		return problem
	}
	if !p.inVault(to) {
		return outsideVault
	}
	if to != from {
		if _, err := p.h.FS().Stat(to); err == nil {
			return p.h.RelPath(to) + " already exists"
		}
	}
	return ""
}

func (p *Plugin) renameActive() {
	d := p.h.ActiveDocument()
	from := d.Path()
	current := path.Base(from)
	p.h.Prompt(plugin.PromptOptions{
		Title: "Rename File", Label: "New name for " + current + ". Links to it are updated.", Initial: current,
		Validate: func(value string) string {
			name := strings.TrimSpace(value)
			if name == "" {
				return "Enter a name"
			}
			return p.placeProblem(from, path.Join(path.Dir(from), p.withExtension(name, from)))
		},
		OnAccept: func(value string) {
			to := path.Join(path.Dir(from), p.withExtension(strings.TrimSpace(value), from))
			if to == from {
				return
			}
			req := plugin.SharedRenameRequest(p.h)
			*req = plugin.RenameRequest{From: from, To: to}
			p.h.RunCommand(plugin.CommandRenameNote)
			if req.Done {
				p.fail("Rename", req.Err)
				return
			}
			links, err := p.h.RenamePath(from, to)
			if err != nil {
				p.fail("Rename", err)
				return
			}
			p.h.Toast(plugin.ToastSuccess, relocated("Renamed to "+path.Base(to), links))
		},
	})
}

func (p *Plugin) withExtension(name, from string) string {
	if path.Ext(name) == "" {
		return name + path.Ext(from)
	}
	return name
}

func relocated(message string, links int) string {
	if links > 0 {
		message += ", updated " + plural(links, "link")
	}
	return message
}

func (p *Plugin) moveActive() {
	d := p.h.ActiveDocument()
	from := d.Path()
	here := p.folderLabel(path.Dir(from))
	p.h.Prompt(plugin.PromptOptions{
		Title: "Move File", Label: "Move " + path.Base(from) + " from " + here + " to which folder? Tab completes; a new name makes the folder. Links to it are updated.",
		Initial:     p.folderValue(path.Dir(from)),
		Placeholder: "folder/",
		Complete:    p.completeFolder,
		Validate: func(value string) string {
			return p.placeProblem(from, path.Join(p.folderPath(value), path.Base(from)))
		},
		OnAccept: func(value string) {
			folder := p.folderPath(value)
			to := path.Join(folder, path.Base(from))
			if to == from {
				return
			}
			if _, err := p.h.FS().Stat(folder); err != nil {
				if err := p.h.CreateFolder(folder); err != nil {
					p.fail("Move", err)
					return
				}
			}
			links, err := p.h.RenamePath(from, to)
			if err != nil {
				p.fail("Move", err)
				return
			}
			p.h.Toast(plugin.ToastSuccess, relocated("Moved "+path.Base(to)+" to "+p.folderLabel(folder), links))
		},
	})
}

func (p *Plugin) folderPath(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "/")
	if value == "" || value == "." {
		return p.h.VaultRoot()
	}
	return path.Join(p.h.VaultRoot(), value)
}

func (p *Plugin) folderValue(dir string) string {
	if dir == p.h.VaultRoot() {
		return ""
	}
	return p.h.RelPath(dir) + "/"
}

func (p *Plugin) folderLabel(dir string) string {
	if dir == p.h.VaultRoot() {
		return "the top folder"
	}
	return p.h.RelPath(dir) + "/"
}

func (p *Plugin) completeFolder(value string) []string {
	return slices.DeleteFunc(p.completePath(value), func(candidate string) bool {
		return !strings.HasSuffix(candidate, "/") || strings.HasPrefix(path.Base(strings.TrimSuffix(candidate, "/")), ".")
	})
}
