package testplugin

import (
	"path"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

const (
	counterOption   = "counter"
	greetingOption  = "greeting"
	startupOption   = "activation_demo"
	generatedFile   = "generated/by-plugin.md"
	alternateTheme  = "rainbow-light"
	previewedTheme  = "trans-dark"
	logLinePrefix   = "hello from"
	generatedHeader = "# Generated\n"
)

func (p *Plugin) registerEnvironmentServices() {
	p.command("count-option", "Increment the Persisted Counter", p.incrementCounterOption)
	p.command("read-options", "Log the Plugin Options", func() {
		greeting, _ := p.h.Options().Value(greetingOption)
		_, hasMissing := p.h.Options().Value("missing")
		p.events.add("option greeting=%v counter=%d missing=%v", greeting, p.counterOption(), hasMissing)
	})
	p.command("wrap-off", "Turn Word Wrap Off in the Settings", func() {
		p.report("Settings", p.h.UpdateSettings(func(s *settings.Settings) { s.Editor.SoftWrap = false }))
	})
	p.command("theme-alternate", "Switch to the Alternate Theme", func() {
		p.report("Theme", p.h.SetTheme(alternateTheme, true))
	})
	p.command("theme-unknown", "Switch to an Unknown Theme", func() {
		p.report("Theme", p.h.SetTheme("no-such-theme", false))
	})
	p.command("theme-preview", "Preview Another Theme", func() {
		if t, ok := p.h.Themes().Get(previewedTheme); ok {
			p.h.PreviewTheme(t)
		}
	})
	p.command("theme-preview-end", "Stop Previewing", func() { p.h.PreviewTheme(nil) })
	p.command("theme-name", "Log the Theme", func() {
		accent := p.h.Style(theme.StatusAccent)
		p.events.add("theme is %s accent-set=%v", p.h.Theme().ID, accent.BG.Set || accent.FG.Set)
	})
	p.documentCommand("copy-name", "Copy the Document Name", func(d plugin.Document) { p.h.CopyText(d.Name()) })
	p.documentCommand("paste-upper", "Paste the Clipboard in Upper Case", func(d plugin.Document) {
		d.Buffer().InsertText(strings.ToUpper(p.h.ClipboardText()))
	})
	p.command("write-file", "Write a File Through the FS Port", p.writeGeneratedFile)
	p.command("list-files", "Log the Vault Files", p.logVaultFiles)
	p.command("log-line", "Write to the Log File", func() { p.h.Logf("%s %s", logLinePrefix, ID) })
	p.command("paths", "Log the Environment Paths", func() {
		p.events.add("settings=%s state-set=%v version-set=%v", path.Base(p.h.SettingsPath()), p.h.StateDir() != "", p.h.Version() != "")
	})
}

func (p *Plugin) counterOption() int64 {
	value, _ := p.h.Options().Value(counterOption)
	n, _ := value.(int64)
	return n
}

func (p *Plugin) incrementCounterOption() {
	next := p.counterOption() + 1
	p.report("Option", p.h.SetOption(counterOption, next))
	p.h.Toast(plugin.ToastInfo, "Counter is now "+strings.Repeat("I", int(next)))
}

func (p *Plugin) writeGeneratedFile() {
	target := path.Join(p.h.VaultRoot(), generatedFile)
	if err := p.h.FS().MkdirAll(path.Dir(target)); err != nil {
		p.report("Write", err)
		return
	}
	if err := p.h.FS().WriteFile(target, []byte(generatedHeader)); err != nil {
		p.report("Write", err)
		return
	}
	_, err := p.h.OpenDocument(generatedFile)
	p.report("Open", err)
}

func (p *Plugin) logVaultFiles() {
	entries, err := p.h.ListDir(p.h.VaultRoot())
	p.report("List", err)
	var names []string
	for _, e := range entries {
		name := e.Name
		if e.IsDir {
			name += "/"
		}
		names = append(names, name)
	}
	p.events.add("%d files; root: %s", len(p.h.Files()), strings.Join(names, " "))
}
