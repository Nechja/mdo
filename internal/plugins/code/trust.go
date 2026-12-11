package code

import (
	"path"
	"strings"

	cc "mdoffice/internal/core/code"
	trustlist "mdoffice/internal/core/trust"
	"mdoffice/internal/plugin"
)

const (
	optionTrustAll = "trust_all"
	askedFile      = "code-trust-asked"
)

type trust struct {
	list        trustlist.List
	loaded      bool
	asked       bool
	askedList   trustlist.List
	askedLoaded bool
}

func (l *clients) statePath(name string) string {
	dir := l.p.h.StateDir()
	if dir == "" {
		return ""
	}
	return path.Join(dir, name)
}

func (l *clients) loadList(name string, list *trustlist.List, loaded *bool) *trustlist.List {
	if !*loaded {
		*loaded = true
		if file := l.statePath(name); file != "" {
			if data, err := l.p.h.FS().ReadFile(file); err == nil {
				*list = trustlist.Parse(string(data))
			}
		}
	}
	return list
}

func (l *clients) trustList() *trustlist.List {
	return l.loadList(trustlist.File, &l.trust.list, &l.trust.loaded)
}

func (l *clients) askedList() *trustlist.List {
	return l.loadList(askedFile, &l.trust.askedList, &l.trust.askedLoaded)
}

func (l *clients) writeList(name string, list *trustlist.List) bool {
	file := l.statePath(name)
	if file == "" {
		return true
	}
	fsys := l.p.h.FS()
	if err := fsys.MkdirAll(path.Dir(file)); err != nil {
		return false
	}
	return fsys.WriteFile(file, []byte(list.String())) == nil
}

func (l *clients) saveTrust() {
	if !l.writeList(trustlist.File, l.trustList()) {
		l.p.h.Toast(plugin.ToastWarn, "Could not save the trusted projects list; trust lasts until mdo quits")
	}
}

func (l *clients) trustAll() bool { return l.p.boolOption(optionTrustAll, false) }

func (l *clients) trustFolder(root string) string {
	vault := l.p.h.VaultRoot()
	if vault != "" && (root == vault || len(root) > len(vault) && root[:len(vault)+1] == vault+"/") {
		return vault
	}
	return root
}

func (l *clients) trusted(root string) bool {
	return l.trustAll() || l.trustList().Trusted(root)
}

func (l *clients) askTrust(root string, again bool) {
	folder := l.trustFolder(root)
	if l.trust.asked && !again {
		return
	}
	l.trust.asked = true
	if !again {
		if l.askedList().Trusted(folder) {
			return
		}
		l.askedList().Add(folder)
		l.writeList(askedFile, l.askedList())
	}
	l.p.h.ToastWithAction(plugin.ToastWarn,
		"Language servers can run code from this project. Trust "+l.display(folder)+"? "+l.trustTwin(),
		plugin.ToastAction{Label: "Trust", Run: func() { l.grant(folder) }, ClickOnly: true})
}

func (l *clients) trustTwin() string {
	palette := l.p.h.CommandKeys("view.command-palette")
	if palette == "" {
		return "(Command Palette › Trust This Project)"
	}
	return "(" + palette + " › Trust This Project)"
}

func (l *clients) display(folder string) string {
	if folder == l.p.h.VaultRoot() {
		return path.Base(folder)
	}
	if home := strings.TrimRight(l.p.h.Getenv("HOME"), "/"); home != "" && strings.HasPrefix(folder, home+"/") {
		return "~" + folder[len(home):]
	}
	return folder
}

func (l *clients) grant(folder string) {
	l.trustList().Add(folder)
	l.saveTrust()
	l.halted = map[string]bool{}
	l.p.h.SetStatusMessage("Trusted " + l.display(folder) + " · starting language servers")
	for _, d := range l.p.h.Documents() {
		if isCode(d) && d.Path() != "" {
			l.ensure(d, d != l.p.h.ActiveDocument(), func(*client) {})
		}
	}
	l.p.h.Redraw()
}

func (l *clients) revoke(dir string) {
	folder := l.trustFolder(dir)
	if !l.trustList().Revoke(folder) && !l.trustList().Revoke(dir) {
		if by, ok := l.trustList().Covering(dir); ok {
			l.p.h.ToastWithAction(plugin.ToastInfo,
				"Trusted through "+l.display(by)+"; revoke that instead?",
				plugin.ToastAction{Label: "Revoke " + l.display(by), Run: func() { l.revoke(by) }})
		}
		return
	}
	l.saveTrust()
	if l.askedList().Revoke(folder) || l.askedList().Revoke(dir) {
		l.writeList(askedFile, l.askedList())
	}
	for _, c := range l.byKey {
		if !l.trusted(c.root) {
			l.stop(c)
		}
	}
	l.trust.asked = true
	l.p.h.SetStatusMessage("Revoked trust for " + l.display(l.trustFolder(dir)) + " · language servers stopped")
	l.p.h.Redraw()
}

func (l *clients) activeRoot() (string, cc.ServerSpec, bool) {
	d := l.p.activeCode()
	if d == nil || d.Path() == "" {
		return "", cc.ServerSpec{}, false
	}
	spec, key, ok := l.spec(d.Markdown().Language())
	if !ok {
		return "", cc.ServerSpec{}, false
	}
	root, _ := l.rootFor(key, d.Path())
	if root == "" {
		root = l.p.h.VaultRoot()
	}
	return root, spec, true
}

func (p *Plugin) registerTrust() {
	l := p.lsp
	p.h.AddCommand(plugin.Command{
		ID: "code.trust-project", Title: "Trust This Project", Category: "Code",
		Enabled: func() bool {
			root, _, ok := l.activeRoot()
			return ok && !l.trusted(root)
		},
		Run: func() {
			if root, _, ok := l.activeRoot(); ok {
				l.grant(l.trustFolder(root))
			}
		},
	})
	p.h.AddCommand(plugin.Command{
		ID: "code.revoke-trust", Title: "Revoke Project Trust", Category: "Code",
		Enabled: func() bool {
			root, _, ok := l.activeRoot()
			return ok && !l.trustAll() && l.trustList().Trusted(root)
		},
		Run: func() {
			if root, _, ok := l.activeRoot(); ok {
				l.revoke(root)
			}
		},
	})
	p.h.AddMenuItems(plugin.MenuTools, 30, p.developerItem("code.trust-project"), p.developerItem("code.revoke-trust"))
}
