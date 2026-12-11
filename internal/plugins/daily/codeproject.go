package daily

import (
	"path"
	"strings"

	"mdoffice/internal/core/dailyguess"
	"mdoffice/internal/plugin"
)

const startFolderSetting = "settingsui.setting.vault.root"

func (p *Plugin) notesRoot() string {
	if p.awayFromCode() {
		return p.personalRoot()
	}
	return p.h.VaultRoot()
}

func (p *Plugin) awayFromCode() bool {
	if !p.h.CodeProject() {
		return false
	}
	if days, _ := p.notes(); len(days) > 0 {
		return false
	}
	if p.offeredHere(offerExisting) {
		return true
	}
	g, found := p.guessElsewhere()
	return !found || g.Count < dailyguess.MinNotes
}

func (p *Plugin) personalRoot() string {
	root := strings.TrimSpace(p.h.Settings().Vault.Root)
	if root == "~" || strings.HasPrefix(root, "~/") {
		home := strings.TrimSuffix(p.h.Getenv("HOME"), "/")
		if home == "" {
			return ""
		}
		root = home + root[1:]
	}
	if !path.IsAbs(root) {
		return ""
	}
	root = path.Clean(root)
	repo := p.h.VaultRoot()
	if root == repo || strings.HasPrefix(path.Join(root, p.folder())+"/", repo+"/") {
		return ""
	}
	if info, err := p.h.FS().Stat(root); err != nil || !info.IsDir() {
		return ""
	}
	return root
}

func (p *Plugin) checkWrite(file string) error {
	if p.notesRoot() != p.h.VaultRoot() {
		return nil
	}
	return p.h.CheckDerivedWrite(file)
}

func (p *Plugin) todayInCodeProject() bool {
	if !p.awayFromCode() {
		return false
	}
	if p.personalRoot() != "" {
		p.openToday()
		return true
	}
	p.openUnsavedToday()
	return true
}

func (p *Plugin) openUnsavedToday() {
	day := p.today()
	name := p.nameFor(day) + ".md"
	content, cursor, _, _ := p.render(day, name)
	heading, _, _ := strings.Cut(content, "\n")
	for _, d := range p.h.Documents() {
		if d.Untitled() && d.Buffer().LineCount() > 0 && d.Buffer().Line(0) == heading {
			p.h.ActivateDocument(d)
			return
		}
	}
	d := plugin.NewDraft(p.h, content)
	p.h.RevealPosition(d, caretAt(d.Buffer(), content, cursor))
	p.h.ToastWithAction(plugin.ToastInfo, "Today's note is unsaved: this is a code project. Save it where you keep notes, or pick a start folder",
		plugin.ToastAction{Label: "Choose Folder…", Run: func() { p.h.RunChosenCommand(startFolderSetting) }})
}
