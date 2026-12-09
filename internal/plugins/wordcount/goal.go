package wordcount

import (
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/plugin"
)

const (
	optionGoal = "daily_goal"
	goalFile   = "words-today"
	dayLayout  = "2006-01-02"
)

type tally struct {
	day     string
	carried int
	base    map[int]int
	last    map[int]int
	loaded  bool
}

func newTally() tally { return tally{base: map[int]int{}, last: map[int]int{}} }

func (t *tally) rollOver(today string) {
	if t.day == today {
		return
	}
	t.day, t.carried = today, 0
	for id, words := range t.last {
		t.base[id] = words
	}
}

func (t *tally) counted(id, words int) {
	if _, ok := t.base[id]; !ok {
		t.base[id] = words
	}
	t.last[id] = words
}

func (t *tally) closed(id int) {
	t.carried += max(0, t.last[id]-t.base[id])
	delete(t.base, id)
	delete(t.last, id)
}

func (t *tally) written() int {
	total := t.carried
	for id, words := range t.last {
		total += max(0, words-t.base[id])
	}
	return total
}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(plugin.OptionSpec{
		Key: optionGoal, Label: "Daily word goal", Kind: plugin.OptionInt, Default: 0, Min: 0, Max: 100000,
		Description: "Words to write each day; the status bar shows today's progress. 0 turns it off.",
	})
}

func (p *Plugin) goal() int { return max(0, p.h.Options().Int(optionGoal, 0)) }

func (p *Plugin) today() string { return time.Now().Format(dayLayout) }

func (p *Plugin) goalPath() string {
	if dir := p.h.StateDir(); dir != "" {
		return path.Join(dir, goalFile)
	}
	return ""
}

func (p *Plugin) loadTally() {
	p.tally.loaded = true
	p.tally.day = p.today()
	file := p.goalPath()
	if file == "" {
		return
	}
	data, err := p.h.FS().ReadFile(file)
	if err != nil {
		return
	}
	day, words, ok := strings.Cut(strings.TrimSpace(string(data)), " ")
	if n, err := strconv.Atoi(words); ok && err == nil && day == p.tally.day {
		p.tally.carried = n
	}
}

func (p *Plugin) saveTally() {
	file := p.goalPath()
	if file == "" || p.goal() == 0 {
		return
	}
	fsys := p.h.FS()
	data := []byte(fmt.Sprintf("%s %d\n", p.tally.day, p.tally.written()))
	if err := fsys.MkdirAll(path.Dir(file)); err == nil {
		if err := fsys.WriteFile(file, data); err != nil {
			p.h.Logf("word goal: %v", err)
		}
	}
}

func (p *Plugin) recordCount(id, words int) {
	if !p.tally.loaded {
		p.loadTally()
	}
	p.tally.rollOver(p.today())
	before := p.tally.written()
	p.tally.counted(id, words)
	if p.tally.written() != before {
		p.saveSoon()
	}
}

func (p *Plugin) goalText() string {
	goal := p.goal()
	if goal == 0 {
		return ""
	}
	if !p.tally.loaded {
		p.loadTally()
	}
	p.tally.rollOver(p.today())
	return fmt.Sprintf("%d / %d words today", p.tally.written(), goal)
}

func (p *Plugin) goalCompact() string {
	if p.goal() == 0 {
		return ""
	}
	return fmt.Sprintf("%d/%d", p.tally.written(), p.goal())
}
