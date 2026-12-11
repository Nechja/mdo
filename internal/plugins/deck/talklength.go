package deck

import (
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const (
	cmdTalkLength = ID + ".talk-length"
	maxTalkLength = 24 * 60
)

func (p *Plugin) registerTalkLength() {
	p.h.AddCommand(plugin.Command{
		ID: cmdTalkLength, Title: "Set Talk Length…", Category: category,
		Keywords: []string{"rehearse", "rehearsal", "timer", "duration", "talk length", "minutes", "pace"},
		Enabled:  p.timedDeck,
		Run: func() {
			if d := p.h.ActiveDocument(); d != nil {
				p.askTalkLength(d)
			}
		},
	})
}

func (p *Plugin) timedDeck() bool {
	return p.writingDeck() || p.writing() && p.state(p.h.ActiveDocument()).meta.Duration > 0
}

func talkMinutes(value string) (int, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, true
	}
	d := slide.ParseDuration(value)
	minutes := int((d + time.Minute - 1) / time.Minute)
	return minutes, minutes > 0 && minutes <= maxTalkLength
}

func (p *Plugin) askTalkLength(d plugin.Document) {
	initial := ""
	if planned := p.fresh(d).meta.Duration; planned > 0 {
		initial = strconv.Itoa(int((planned + time.Minute - 1) / time.Minute))
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Set Talk Length", Label: "Talk length, like 20, 20 min, 1h or 1:30; the N timer shows time left and pace (empty removes it)", Initial: initial,
		Validate: func(value string) string {
			if _, ok := talkMinutes(value); !ok {
				return "Type a length like 20, 20 min, 1h or 1:30"
			}
			return ""
		},
		OnAccept: func(value string) {
			minutes, _ := talkMinutes(value)
			p.setTalkLength(d, minutes)
		},
	})
}

func (p *Plugin) setTalkLength(d plugin.Document, minutes int) {
	value := ""
	if minutes > 0 {
		value = strconv.Itoa(minutes) + "m"
	}
	e, ok := durationEdit(p.fresh(d).lines, value)
	if !ok {
		return
	}
	b := d.Buffer()
	cur := b.Cursor()
	if err := d.ReplaceLines(e.First, e.Last, e.Lines); err != nil {
		p.report("Deck", err)
		return
	}
	if cur.Line >= e.First {
		cur.Line += len(e.Lines) - (e.Last - e.First + 1)
	}
	cur.Line = min(max(cur.Line, 0), b.LineCount()-1)
	cur.Col = min(cur.Col, len(b.Line(cur.Line)))
	b.MoveTo(cur, false)
	p.h.RevealPosition(d, buffer.Pos{Line: cur.Line, Col: cur.Col})
	p.h.FocusEditor()
	if minutes == 0 {
		p.say(d, "Talk length removed")
		return
	}
	p.say(d, "Talk length: "+plural(minutes, "minute")+" · N shows the timer while presenting")
}

func durationEdit(lines []string, value string) (lineEdit, bool) {
	end, ok := frontMatterEnd(lines)
	if !ok {
		if value == "" {
			return lineEdit{}, false
		}
		out := []string{"---", "duration: " + value, "---"}
		if len(lines) > 0 {
			out = append(out, lines[0])
		}
		return lineEdit{First: 0, Last: 0, Lines: out}, true
	}
	at := -1
	for i := 1; i < end; i++ {
		if metaKey(lines[i]) != "duration" {
			continue
		}
		if at < 0 || !indented(lines[i]) {
			at = i
		}
	}
	switch {
	case at >= 0 && value == "":
		return lineEdit{First: at, Last: at}, true
	case at >= 0:
		indent := lines[at][:len(lines[at])-len(strings.TrimLeft(lines[at], " \t"))]
		return lineEdit{First: at, Last: at, Lines: []string{metaLine(indent, "duration", value)}}, true
	case value == "":
		return lineEdit{}, false
	}
	return lineEdit{First: end, Last: end, Lines: []string{"duration: " + value, lines[end]}}, true
}
