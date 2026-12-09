package daily

import (
	"encoding/json"
	"path"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const optionObsidianOffered = "obsidian_offered"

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
	if p.h.Options().Bool(optionObsidianOffered, false) {
		return
	}
	var daily obsidianDaily
	if !p.readObsidian("daily-notes.json", &daily) {
		return
	}
	_ = p.h.SetOption(optionObsidianOffered, true)
	p.h.ToastWithAction(plugin.ToastInfo, "Use your Obsidian daily-note settings?", plugin.ToastAction{
		Label: "Use Them",
		Run:   func() { p.useObsidian(daily) },
	})
}

func (p *Plugin) useObsidian(daily obsidianDaily) {
	clean := func(s string) string { return strings.Trim(strings.ReplaceAll(strings.TrimSpace(s), "\\", "/"), "/") }
	_ = p.h.SetOption(optionFolder, clean(daily.Folder))
	_ = p.h.SetOption(optionFormat, strings.TrimSpace(daily.Format))
	template := clean(daily.Template)
	if template != "" && path.Ext(template) == "" {
		template += ".md"
	}
	_ = p.h.SetOption(optionTemplate, template)
	var templates obsidianTemplates
	if p.readObsidian("templates.json", &templates) && clean(templates.Folder) != "" {
		folder := clean(templates.Folder)
		p.fail("Settings", p.h.UpdateSettings(func(s *settings.Settings) { s.Notes.TemplatesFolder = folder }))
	}
	p.h.SetStatusMessage("Daily notes now follow your Obsidian settings")
}
