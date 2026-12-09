package testplugin

import (
	"errors"
	"strconv"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

func (p *Plugin) registerVirtual() {
	revision := 0
	p.command("open-revision", "Open a Virtual Revision", func() {
		revision++
		d := p.h.OpenVirtualDocument(plugin.VirtualDocument{
			Key: "test:revision", Name: "Notes.md @ r" + strconv.Itoa(revision), LanguageHint: "Notes.md",
			Content: "# Revision " + strconv.Itoa(revision) + "\nold body\n",
		})
		p.h.SetStatusMessage("virtual key " + p.h.VirtualKey(d))
	})
	p.documentCommand("toggle-read-only", "Toggle Read-Only", func(d plugin.Document) {
		d.Buffer().SetReadOnly(!d.Buffer().ReadOnly())
	})
	p.documentCommand("apply-edit", "Apply an Edit Through the Plugin API", func(d plugin.Document) {
		err := d.ReplaceLines(0, 0, []string{"# Replaced by the plugin"})
		p.h.Toast(plugin.ToastInfo, "Apply refused as read-only: "+strconv.FormatBool(errors.Is(err, buffer.ErrReadOnly)))
		p.report("Apply", err)
	})
}
