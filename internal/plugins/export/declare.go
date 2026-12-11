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
		plugin.OptionSpec{Key: optionPaper, Label: "Paper size", Kind: plugin.OptionChoice, Default: paperAuto, Choices: []string{paperAuto, paperLetter, paperA4},
			Description: "Page size for PDF and printing; auto follows your language and region settings, Letter when unknown."},
		plugin.OptionSpec{Key: optionPDFStyle, Label: "PDF style", Kind: plugin.OptionChoice, Default: pdfNeutral, Choices: []string{pdfNeutral, pdfLight},
			Description: "Neutral prints black on white; light uses the light theme's colours and stripes."},
		plugin.OptionSpec{Key: optionSlidesStyle, Label: "Slides PDF style", Kind: plugin.OptionChoice, Default: slidesLight, Choices: []string{slidesLight, slidesTheme},
			Description: "Light prints slides in light colours; theme keeps the deck's own colours."},
		plugin.OptionSpec{Key: optionCompileCover, Label: "Compile: title page", Kind: plugin.OptionBool, Default: false,
			Description: "Start a compiled folder with a page showing its title."},
		plugin.OptionSpec{Key: optionCompileTOC, Label: "Compile: table of contents", Kind: plugin.OptionBool, Default: false,
			Description: "Start a compiled folder with a linked list of its headings."},
		plugin.OptionSpec{Key: optionCompileTitle, Label: "Compile: title", Kind: plugin.OptionText, Default: "",
			Description: "Title on the title page of compiled notes; empty uses the first note's title: line."},
		plugin.OptionSpec{Key: optionCompileNotes, Label: "Compile: notes after each chapter", Kind: plugin.OptionBool, Default: false,
			Description: "Put footnotes and cited references at the end of each chapter instead of at the end of the compiled document."},
		plugin.OptionSpec{Key: optionLanguage, Label: "Document language", Kind: plugin.OptionText, Default: "",
			Description: "Language exported pages are marked with, like fr or de-CH; it names the contents list too. A note's lang: line comes first; empty follows your system language."},
		plugin.OptionSpec{Key: optionOutsideLinks, Label: "Compile: links to other notes", Kind: plugin.OptionChoice, Default: outsideText, Choices: []string{outsideText, outsideLink},
			Description: "In a compiled folder, links to notes left out become plain text or stay links."},
	)
}
