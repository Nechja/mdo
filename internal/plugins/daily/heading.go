package daily

import (
	"strings"
	"time"

	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/locale"
	"mdoffice/internal/core/settings"
)

func (p *Plugin) locale() locale.Locale { return locale.FromEnv(p.h.Getenv, "LC_TIME") }

func (p *Plugin) headingStyle(day time.Time, custom string) datefmt.Style {
	here := p.locale()
	long := datefmt.LongFormat(here.Language, here.Territory)
	global := p.h.Settings().DateFormat
	if custom != "" && !usableLayout(datefmt.Layout(custom)) {
		custom = ""
	}
	if s, ok := p.existingHeadingStyle(day, custom, global, long); ok {
		return s
	}
	switch {
	case custom != "":
		return datefmt.Style{Format: custom}
	case global != settings.DefaultDateFormat || long == "":
		return datefmt.Style{Format: global}
	}
	return datefmt.Style{Format: long}
}

func (p *Plugin) existingHeadingStyle(day time.Time, preferred ...string) (datefmt.Style, bool) {
	days, files := p.notes()
	for i := len(days) - 1; i >= 0; i-- {
		if !days[i].Before(day) {
			continue
		}
		data, err := p.h.FS().ReadFile(files[days[i]])
		if err != nil {
			continue
		}
		if heading, ok := firstHeading(string(data)); ok {
			return datefmt.StyleOf(days[i], heading, p.locale().Language, preferred...)
		}
	}
	return datefmt.Style{}, false
}

func firstHeading(text string) (string, bool) {
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "# "); ok {
			return strings.TrimSpace(rest), true
		}
	}
	return "", false
}
