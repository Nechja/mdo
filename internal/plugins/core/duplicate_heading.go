package core

import (
	"path"
	"strings"

	"mdoffice/internal/plugin"
)

func stem(file string) string { return strings.TrimSuffix(path.Base(file), path.Ext(file)) }

func namedHeading(d plugin.Document, name string) (int, bool) {
	b := d.Buffer()
	for i := 0; i < b.LineCount(); i++ {
		if d.Markdown().HeadingLevel(i) == 0 {
			continue
		}
		line := b.Line(i)
		return i, strings.HasPrefix(line, "#") && strings.Contains(line, name)
	}
	return 0, false
}

func (p *Plugin) offerHeadingRename(d plugin.Document, file, target, message string) {
	from, to := stem(file), stem(target)
	line, ok := namedHeading(d, from)
	if !ok || from == to {
		p.h.SetStatusMessage(message)
		return
	}
	p.h.ToastWithAction(plugin.ToastInfo, message, plugin.ToastAction{Label: "Change Heading to " + to, Run: func() {
		current := d.Buffer().Line(line)
		if !strings.Contains(current, from) {
			return
		}
		if err := d.ReplaceLines(line, line, []string{strings.Replace(current, from, to, 1)}); err != nil {
			p.fail("Duplicate", err)
			return
		}
		if err := p.h.SaveDocument(d); err != nil {
			p.fail("Duplicate", err)
		}
	}})
}
