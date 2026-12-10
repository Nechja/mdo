package daily

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/dailyguess"
	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
)

const (
	offersFile    = "daily-offers"
	offerExisting = "existing"
	offerObsidian = "obsidian"
)

func (p *Plugin) offersPath() string {
	if dir := p.h.StateDir(); dir != "" {
		return path.Join(dir, offersFile)
	}
	return ""
}

func (p *Plugin) offerKey(kind string) string { return kind + " " + p.h.VaultRoot() }

func (p *Plugin) offeredHere(kind string) bool {
	file := p.offersPath()
	if file == "" {
		return false
	}
	data, err := p.h.FS().ReadFile(file)
	return err == nil && slices.Contains(strings.Split(string(data), "\n"), p.offerKey(kind))
}

func (p *Plugin) markOffered(kind string) {
	file := p.offersPath()
	if file == "" || p.offeredHere(kind) {
		return
	}
	data, _ := p.h.FS().ReadFile(file)
	fsys := p.h.FS()
	if err := fsys.MkdirAll(path.Dir(file)); err == nil {
		if err := fsys.WriteFile(file, append(data, []byte(p.offerKey(kind)+"\n")...)); err != nil {
			p.h.Logf("daily: %v", err)
		}
	}
}

func (p *Plugin) guessElsewhere() (dailyguess.Guess, bool) {
	var files []string
	for _, file := range p.h.Files() {
		if rel := p.h.RelPath(file); !strings.HasPrefix(rel, "/") {
			files = append(files, rel)
		}
	}
	g, ok := dailyguess.Find(files, p.h.Getenv)
	if !ok || g.Folder == p.folder() && dailyLayout(g.Format, "") == p.format() {
		return g, false
	}
	return g, true
}

func (p *Plugin) existingNotes() (dailyguess.Guess, bool) {
	if days, _ := p.notes(); len(days) > 0 || p.pinnedHere() {
		return dailyguess.Guess{}, false
	}
	return p.guessElsewhere()
}

func (p *Plugin) pinnedHere() bool {
	if settings.HomeLike(p.h.VaultRoot(), p.h.Getenv) {
		return false
	}
	data, err := p.h.FS().ReadFile(path.Join(p.h.VaultRoot(), settings.FolderFile))
	if err != nil {
		return false
	}
	section := ""
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			section = strings.Trim(line, "[] ")
			continue
		}
		key, _, ok := strings.Cut(line, "=")
		if key = strings.TrimSpace(key); ok && section == "daily" && (key == optionFolder || key == optionFormat) {
			return true
		}
	}
	return false
}

func (p *Plugin) todayElsewhere(day time.Time) (string, bool) {
	g, ok := p.guessElsewhere()
	if !ok {
		return "", false
	}
	file := path.Join(p.h.VaultRoot(), g.Folder, day.Format(datefmt.Layout(g.Format))+".md")
	_, err := p.h.FS().Stat(file)
	return file, err == nil
}

func (p *Plugin) formatName() string {
	for _, format := range []string{p.text(optionFormat, ""), p.h.Settings().DateFormat} {
		if format != "" && dailyLayout(format, "") == p.format() {
			return format
		}
	}
	return "YYYY-MM-DD"
}

func (p *Plugin) openTodayOrOffer() {
	if p.todayInCodeProject() {
		return
	}
	if p.offeredHere(offerExisting) {
		p.openToday()
		return
	}
	g, found := p.existingNotes()
	if !found {
		p.openToday()
		return
	}
	use, keep := choiceLabels(g, p.folder(), p.formatName(), g.Other != "" || dailyLayout(g.Format, "") != p.format())
	message := fmt.Sprintf("Use %s (%d notes, %s)?\nThis folder already has daily notes there; mdo can keep using them.", folderName(g.Folder), g.Count, g.Format)
	buttons := []plugin.Button{{Label: use, Default: true}}
	formats := []string{g.Format}
	if g.Other != "" {
		message = fmt.Sprintf("Use %s (%d notes, %s)?\nNo day in these names is past the 12th, so they could also be %s.", folderName(g.Folder), g.Count, g.Format, g.Other)
		other, _ := choiceLabels(dailyguess.Guess{Folder: g.Folder, Format: g.Other, Count: g.Count}, p.folder(), p.formatName(), true)
		buttons = append(buttons, plugin.Button{Label: other})
		formats = append(formats, g.Other)
	}
	buttons = append(buttons, plugin.Button{Label: keep})
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Daily Notes",
		Message: message,
		Buttons: buttons,
		OnChoice: func(index int) {
			if index >= 0 {
				p.markOffered(offerExisting)
			}
			switch {
			case index >= 0 && index < len(formats):
				p.useForThisFolder(map[string]string{optionFolder: g.Folder, optionFormat: formats[index]})
				p.openToday()
			case index == len(formats):
				p.openToday()
			}
		},
	})
}

func choiceLabels(g dailyguess.Guess, folder, format string, formatDiffers bool) (use, keep string) {
	switch {
	case g.Folder == folder:
		return "Use " + g.Format, "Keep " + format
	case strings.EqualFold(g.Folder, folder):
		return fmt.Sprintf("Use %s (%d notes, %s)", folderName(g.Folder), g.Count, g.Format), "Keep " + folderName(folder) + " (no notes yet, " + format + ")"
	case formatDiffers:
		return "Use " + folderName(g.Folder) + " (" + g.Format + ")", "Keep " + folderName(folder) + " (" + format + ")"
	}
	return "Use " + folderName(g.Folder), "Keep " + folderName(folder)
}

func folderName(folder string) string {
	if folder == "" {
		return "the top folder"
	}
	return folder + "/"
}

func (p *Plugin) ensureFolderFile() {
	file := path.Join(p.h.VaultRoot(), settings.FolderFile)
	if _, err := p.h.FS().Stat(file); err == nil {
		return
	}
	p.fail("Could not write "+settings.FolderFile, p.h.FS().WriteFile(file, []byte(settings.Folder{}.TOML())))
}

func (p *Plugin) useForThisFolder(options map[string]string) {
	if plugin.CanKeepFolderSettings(p.h) && !p.h.SharedRepository() {
		p.ensureFolderFile()
	}
	for _, key := range []string{optionFolder, optionFormat, optionTemplate} {
		if v, ok := options[key]; ok {
			p.fail("Settings", p.h.SetOption(key, v))
		}
	}
}
