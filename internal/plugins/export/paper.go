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
