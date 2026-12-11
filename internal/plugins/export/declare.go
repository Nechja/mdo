package export

import "mdoffice/internal/plugin"

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: "wrap", Label: "Plain text width", Kind: plugin.OptionInt, Default: 80, Min: minWrapWidth, Max: 400,
			Description: "Plain-text wrap column."},
		plugin.OptionSpec{Key: "link_extension", Label: "Wikilink target", Kind: plugin.OptionChoice, Default: "html", Choices: []string{"html", "md"},
			Description: "Extension for exported wikilinks."},
		plugin.OptionSpec{Key: "pixel_scale", Label: "Pixel art scale", Kind: plugin.OptionInt, Default: 8, Min: 1, Max: 64,
			Description: "Screen pixels per drawing pixel in HTML."},
		plugin.OptionSpec{Key: "toc", Label: "Table of contents", Kind: plugin.OptionBool, Default: false,
			Description: "Add a table of contents to HTML exports."},
		plugin.OptionSpec{Key: "line_breaks", Label: "Keep line breaks", Kind: plugin.OptionBool, Default: false,
			Description: "Preserve single line breaks inside paragraphs."},
		plugin.OptionSpec{Key: "browser", Label: "Browser for PDF", Kind: plugin.OptionText, Default: "",
			Description: "Chrome/Chromium binary path (empty = auto-detect on PATH)."},
		plugin.OptionSpec{Key: "remote_images", Label: "Load remote images", Kind: plugin.OptionBool, Default: false,
			Description: "Allow PDF export to fetch remote images (off = offline placeholder)."},
		plugin.OptionSpec{Key: optionPaper, Label: "Paper size", Kind: plugin.OptionChoice, Default: paperAuto, Choices: []string{paperAuto, paperLetter, paperA4},
			Description: "PDF paper size (auto follows locale, defaults to Letter)."},
		plugin.OptionSpec{Key: optionPDFStyle, Label: "PDF style", Kind: plugin.OptionChoice, Default: pdfNeutral, Choices: []string{pdfNeutral, pdfLight},
			Description: "Neutral: black on white; light: light theme colours."},
		plugin.OptionSpec{Key: optionSlidesStyle, Label: "Slides PDF style", Kind: plugin.OptionChoice, Default: slidesLight, Choices: []string{slidesLight, slidesTheme},
			Description: "Light: light colours; theme: deck colours."},
		plugin.OptionSpec{Key: optionCompileCover, Label: "Compile: title page", Kind: plugin.OptionBool, Default: false,
			Description: "Add a title page to compiled folders."},
		plugin.OptionSpec{Key: optionCompileTOC, Label: "Compile: table of contents", Kind: plugin.OptionBool, Default: false,
			Description: "Add a table of contents to compiled folders."},
		plugin.OptionSpec{Key: optionCompileTitle, Label: "Compile: title", Kind: plugin.OptionText, Default: "",
			Description: "Compiled title page text (empty = first note's title)."},
		plugin.OptionSpec{Key: optionCompileNotes, Label: "Compile: notes after each chapter", Kind: plugin.OptionBool, Default: false,
			Description: "Place footnotes and citations per chapter instead of at the end."},
		plugin.OptionSpec{Key: optionLanguage, Label: "Document language", Kind: plugin.OptionText, Default: "",
			Description: "Export HTML lang tag (e.g. fr, de-CH). Note lang: overrides; empty uses system."},
		plugin.OptionSpec{Key: optionOutsideLinks, Label: "Compile: links to other notes", Kind: plugin.OptionChoice, Default: outsideText, Choices: []string{outsideText, outsideLink},
			Description: "Render links to excluded notes as plain text or links."},
	)
}
