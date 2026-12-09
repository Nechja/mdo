package export

import (
	"os"
	"strings"

	"mdoffice/internal/core/theme"
)

const (
	optionPaper    = "paper"
	paperAuto      = "auto"
	paperLetter    = "letter"
	paperA4        = "A4"
	optionPDFStyle = "pdf_style"
	pdfNeutral     = "neutral"
	pdfLight       = "light"
	outsideText    = "text"
	outsideLink    = "link"
)

var letterTerritories = map[string]bool{"US": true, "CA": true, "MX": true, "PH": true, "CL": true, "CO": true, "VE": true, "CR": true, "GT": true, "PR": true}

func (p *Plugin) paperSize() string {
	switch strings.ToLower(p.stringOption(optionPaper, paperAuto)) {
	case "a4":
		return paperA4
	case paperLetter:
		return paperLetter
	}
	return localePaper(os.Getenv)
}

func (p *Plugin) otherPaper() string {
	if p.paperSize() == paperA4 {
		return paperLetter
	}
	return paperA4
}

func (p *Plugin) pdfStyle() string {
	if p.stringOption(optionPDFStyle, pdfNeutral) == pdfLight {
		return pdfLight
	}
	return pdfNeutral
}

func (p *Plugin) otherPDFStyle() string {
	if p.pdfStyle() == pdfLight {
		return pdfNeutral
	}
	return pdfLight
}

func (p *Plugin) pdfSettings() string {
	paper, style := "Letter", "Plain"
	if p.paperSize() == paperA4 {
		paper = "A4"
	}
	if p.pdfStyle() == pdfLight {
		style = "Light"
	}
	return paper + " · " + style
}

func localePaper(getenv func(string) string) string {
	for _, key := range []string{"LC_ALL", "LC_PAPER", "LANG"} {
		locale := getenv(key)
		if locale == "" {
			continue
		}
		locale, _, _ = strings.Cut(locale, ".")
		locale, _, _ = strings.Cut(locale, "@")
		_, territory, ok := strings.Cut(locale, "_")
		if !ok || locale == "C" || locale == "POSIX" {
			return paperLetter
		}
		if letterTerritories[strings.ToUpper(territory)] {
			return paperLetter
		}
		return paperA4
	}
	return paperLetter
}

func pdfLook(light *theme.Theme, style string) Look {
	return Look{Theme: light, PrintFriendly: true, Neutral: style != pdfLight}
}

func (p *Plugin) slidesStyle() string {
	if p.stringOption(optionSlidesStyle, slidesLight) == slidesTheme {
		return slidesTheme
	}
	return slidesLight
}

func (p *Plugin) otherSlidesStyle() string {
	if p.slidesStyle() == slidesTheme {
		return slidesLight
	}
	return slidesTheme
}

func (p *Plugin) slidesPDFSettings() string {
	if p.slidesStyle() == slidesTheme {
		return "16:9 · Deck colours"
	}
	return "16:9 · Light"
}
