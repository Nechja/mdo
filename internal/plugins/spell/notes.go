package spell

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/settings"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/plugin"
)

const (
	FolderCommand = "spell.folder"
	NoteCommand   = "spell.note"

	folderOption  = "check"
	noteKey       = "spellcheck"
	frontMatterAt = 40
)

type noteSkip struct {
	version uint64
	off     bool
	lang    string
}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{
		Key: folderOption, Label: "Check spelling in this folder", Kind: plugin.OptionChoice, Default: "on", Choices: []string{"on", "off"},
		Description: "Turn off for a folder of notes in a language without a dictionary. A note can also say spellcheck: false at the top.",
	})
}

func folderOff(s settings.Settings) bool {
	v, _ := s.Plugins[ID].Options[folderOption].(string)
	return v == "off"
}

func frontMatter(b *buffer.Buffer) map[string]string {
	out := map[string]string{}
	if b.LineCount() == 0 || strings.TrimSpace(b.Line(0)) != "---" {
		return out
	}
	for i := 1; i < min(b.LineCount(), frontMatterAt); i++ {
		line := b.Line(i)
		if t := strings.TrimSpace(line); t == "---" || t == "..." {
			return out
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(key))] = strings.Trim(strings.TrimSpace(value), `"'`)
	}
	return map[string]string{}
}

func switchedOff(value string) bool {
	switch strings.ToLower(value) {
	case "false", "no", "off", "0":
		return true
	}
	return false
}

func (p *Plugin) noteSettings(d plugin.Document) noteSkip {
	b := d.Buffer()
	if s, ok := p.notes[d.ID()]; ok && s.version == b.Version() {
		return s
	}
	fm := frontMatter(b)
	s := noteSkip{version: b.Version(), off: switchedOff(fm[noteKey]) || switchedOff(fm["spelling"])}
	for _, key := range []string{"lang", "language"} {
		if fm[key] != "" {
			s.lang = fm[key]
			break
		}
	}
	p.notes[d.ID()] = s
	return s
}

func (p *Plugin) otherLanguage(d plugin.Document) corespell.Language {
	lang := corespell.Language(p.noteSettings(d).lang)
	if lang == "" || lang.Base() == p.checker.Language().Base() {
		return ""
	}
	return lang
}

func (p *Plugin) skipReason(d plugin.Document) string {
	switch {
	case p.folderOff:
		return "off in this folder"
	case p.noteSettings(d).off:
		return "off for this note"
	}
	if lang := p.otherLanguage(d); lang != "" {
		return "off for " + languageName(lang)
	}
	return ""
}

func (p *Plugin) skipMessage(d plugin.Document) string {
	switch {
	case p.folderOff:
		return "Spelling is off in this folder. Tools › Check Spelling in This Folder turns it back on."
	case p.noteSettings(d).off:
		return "Spelling is off for this note: it says spellcheck: false at the top. Tools › Check Spelling in This Note turns it back on."
	}
	return "This note is in " + languageName(p.otherLanguage(d)) + " (lang: at the top), and spelling checks " + languageName(p.checker.Language()) + ", so the note is left unchecked."
}

func (p *Plugin) checks(d plugin.Document) bool { return p.ready() && p.skipReason(d) == "" }

func (p *Plugin) setFolderCheck(on bool) {
	h := p.h
	value := "on"
	if !on {
		value = "off"
	}
	if !plugin.CanKeepFolderSettings(h) {
		h.Toast(plugin.ToastInfo, "This folder can't keep its own settings, so spelling can only be turned off everywhere, with Check Spelling as You Type.")
		return
	}
	file := h.VaultRoot() + "/" + settings.FolderFile
	if info, err := h.FS().Stat(file); err != nil || info.IsDir() {
		if err := h.FS().WriteFile(file, []byte(settings.Folder{settings.FolderSpell: value}.TOML())); err != nil {
			h.Toast(plugin.ToastError, "Could not write "+settings.FolderFile+": "+plugin.ErrorReason(err))
			return
		}
	}
	if err := h.UpdateSettings(func(s *settings.Settings) { *s = settings.Folder{settings.FolderSpell: value}.Apply(*s) }); err != nil {
		p.report(err)
		return
	}
	if on {
		h.SetStatusMessage("Spelling is checked in this folder")
	} else {
		h.SetStatusMessage("Spelling is off in this folder; it's kept in " + settings.FolderFile)
	}
}

func (p *Plugin) setNoteCheck(d plugin.Document, on bool) {
	b := d.Buffer()
	end := -1
	if b.LineCount() > 0 && strings.TrimSpace(b.Line(0)) == "---" {
		for i := 1; i < min(b.LineCount(), frontMatterAt); i++ {
			if t := strings.TrimSpace(b.Line(i)); t == "---" || t == "..." {
				end = i
				break
			}
		}
	}
	for i := 1; i < end; i++ {
		key, _, ok := strings.Cut(b.Line(i), ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(key), noteKey) {
			continue
		}
		if on {
			_ = b.ReplaceRange(buffer.Pos{Line: i}, buffer.Pos{Line: i + 1}, "")
		} else {
			_ = b.ReplaceRange(buffer.Pos{Line: i}, buffer.Pos{Line: i, Col: len(b.Line(i))}, noteKey+": false")
		}
		p.noteChanged(on)
		return
	}
	switch {
	case on:
	case end > 0:
		_ = b.ReplaceRange(buffer.Pos{Line: end}, buffer.Pos{Line: end}, noteKey+": false\n")
	default:
		_ = b.ReplaceRange(buffer.Pos{}, buffer.Pos{}, "---\n"+noteKey+": false\n---\n")
	}
	p.noteChanged(on)
}

func (p *Plugin) noteChanged(on bool) {
	p.invalidateAll()
	if on {
		p.h.SetStatusMessage("Spelling is checked in this note")
	} else {
		p.h.SetStatusMessage("Spelling is off for this note (spellcheck: false at the top)")
	}
}

func markdownNote(d plugin.Document) bool {
	return d != nil && d.Markdown().Language() == markdown.LanguageMarkdown
}
