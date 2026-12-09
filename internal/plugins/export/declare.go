package export

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: "wrap", Label: "Plain text width", Kind: plugin.OptionInt, Default: 80, Min: minWrapWidth, Max: 400,
			Description: "Column at which plain-text exports wrap."},
		plugin.OptionSpec{Key: "link_extension", Label: "Wikilink target", Kind: plugin.OptionChoice, Default: "html", Choices: []string{"html", "md"},
			Description: "File extension exported wikilinks point at."},
		plugin.OptionSpec{Key: "pixel_scale", Label: "Pixel art scale", Kind: plugin.OptionInt, Default: 8, Min: 1, Max: 64,
			Description: "Screen pixels per drawing pixel in exported HTML."},
		plugin.OptionSpec{Key: "toc", Label: "Table of contents", Kind: plugin.OptionBool, Default: false,
			Description: "Start HTML exports with a linked list of the headings."},
		plugin.OptionSpec{Key: "line_breaks", Label: "Keep line breaks", Kind: plugin.OptionBool, Default: false,
			Description: "Keep single line breaks inside paragraphs, for addresses and letter headers."},
		plugin.OptionSpec{Key: "browser", Label: "Browser for PDF", Kind: plugin.OptionText, Default: "",
			Description: "Chrome or Chromium binary used to print PDFs; empty finds one on PATH."},
		plugin.OptionSpec{Key: "remote_images", Label: "Load remote images", Kind: plugin.OptionBool, Default: false,
			Description: "Let PDF printing fetch web pictures; off keeps the browser offline and shows a placeholder."},
	)
}
