package daily

import (
	"encoding/json"
	"path"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

type obsidianDaily struct {
	Folder   string `json:"folder"`
	Format   string `json:"format"`
	Template string `json:"template"`
}

type obsidianTemplates struct {
	Folder string `json:"folder"`
}

func (p *Plugin) readObsidian(name string, into any) bool {
	data, err := p.h.FS().ReadFile(path.Join(p.h.VaultRoot(), ".obsidian", name))
	return err == nil && json.Unmarshal(data, into) == nil
}

func (p *Plugin) offerObsidianSettings() {
	if p.offeredHere(offerObsidian) {
		return
	}
	var daily obsidianDaily
	if !p.readObsidian("daily-notes.json", &daily) {
		return
	}
	p.markOffered(offerObsidian)
	p.h.ToastWithAction(plugin.ToastInfo, "Use your Obsidian daily-note settings?", plugin.ToastAction{
		Label: "Use Them",
		Run:   func() { p.useObsidian(daily) },
	})
}

func (p *Plugin) useObsidian(daily obsidianDaily) {
	clean := func(s string) string { return strings.Trim(strings.ReplaceAll(strings.TrimSpace(s), "\\", "/"), "/") }
	template := clean(daily.Template)
	if template != "" && path.Ext(template) == "" {
		template += ".md"
	}
	p.useForThisFolder(map[string]string{optionFolder: clean(daily.Folder), optionFormat: strings.TrimSpace(daily.Format), optionTemplate: template})
	var templates obsidianTemplates
	if p.readObsidian("templates.json", &templates) && clean(templates.Folder) != "" {
		folder := clean(templates.Folder)
		p.fail("Settings", p.h.UpdateSettings(func(s *settings.Settings) { s.Notes.TemplatesFolder = folder }))
	}
	p.h.SetStatusMessage("Daily notes now follow your Obsidian settings")
}
