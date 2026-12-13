package core

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

var versionKeywords = []string{"compare", "changes", "what changed", "diff", "versions", "history", "track changes", "restore", "older", "backup", "older draft", "undo a delete", "undo a merge", "undo a pull"}

const (
	versionTextLimit = 120
	versionWordLimit = 60
	sittingGap       = 20 * time.Minute
	sittingLength    = 2 * time.Hour
)

type version struct {
	plugin.EarlierVersion
	local  bool
	reason history.Reason
	hash   string
	start  time.Time
	since  time.Time
	saves  int
	others []*version
	parent *version
	text   string
	loaded bool
	words  string
}

func (p *Plugin) registerVersions() {
	p.h.AddCommand(plugin.Command{
		ID: comparePrevious, Title: "Compare with Previous Version…", Category: "Edit",
		Keywords: versionKeywords, Enabled: p.canPickNote, Run: p.inANote("Earlier versions of which note?", func() { p.comparePreviousFrom("") }),
	})
}

func (p *Plugin) comparePreviousFrom(query string) {
	d := p.h.ActiveDocument()
	if !p.hasSavedDocument() {
		p.h.Toast(plugin.ToastInfo, "Open a saved note to see its earlier versions.")
		return
	}
	now := time.Now()
	path := d.Path()
	text := d.Buffer().Bytes()
	same := []string{history.Hash(text), history.Hash(append(slices.Clone(text), '\n'))}
	var versions []*version
	for _, v := range p.h.LocalVersions(path) {
		if slices.Contains(same, v.Hash) {
			continue
		}
		versions = append(versions, &version{local: true, reason: v.Reason, hash: v.Hash, since: v.Start(), EarlierVersion: plugin.EarlierVersion{
			At: v.At, When: gitstate.VersionTime(now, v.At), Label: history.Label(now, v),
			Load: func() ([]byte, error) { return p.h.ReadLocalVersion(path, v) },
		}})
	}
	p.gatherVersions(d, plugin.VersionSources(p.h), versions, query)
}

func (p *Plugin) gatherVersions(d plugin.Document, sources []plugin.VersionSource, versions []*version, query string) {
	if len(sources) == 0 {
		p.pickVersion(d, versions, query)
		return
	}
	source, rest := sources[0], sources[1:]
	if source.Versions == nil {
		p.gatherVersions(d, rest, versions, query)
		return
	}
	source.Versions(d, func(more []plugin.EarlierVersion) {
		for _, v := range more {
			versions = append(versions, &version{EarlierVersion: v})
		}
		p.gatherVersions(d, rest, versions, query)
	})
}

func (p *Plugin) versionOffers() []plugin.VersionOffer {
	var offers []plugin.VersionOffer
	for _, source := range plugin.VersionSources(p.h) {
		if source.Offer == nil {
			continue
		}
		if offer, ok := source.Offer(); ok {
			offers = append(offers, offer)
		}
	}
	return offers
}

func sittings(versions []*version) []*version {
	var out []*version
	for _, v := range versions {
		v.saves, v.start = 1, v.began()
		if n := len(out); n > 0 && sameSitting(out[n-1], v) {
			out[n-1].saves++
			out[n-1].start = v.start
			out[n-1].others = append(out[n-1].others, v)
			v.parent = out[n-1]
			continue
		}
		out = append(out, v)
	}
	return out
}

func (v *version) began() time.Time {
	if v.since.IsZero() || v.since.After(v.At) {
		return v.At
	}
	return v.since
}

func sameSitting(row, v *version) bool {
	return row.local && v.local && row.reason == history.Saved && v.reason == history.Saved &&
		row.start.Sub(v.At) < sittingGap && row.At.Sub(v.start) <= sittingLength && sameDay(row.At, v.start)
}

func sameDay(a, b time.Time) bool {
	b = b.In(a.Location())
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

func wordChange(older, newer string) (added, removed int) {
	a, b := strings.Fields(older), strings.Fields(newer)
	for _, h := range gitstate.DiffLines(a, b) {
		added += h.NewCount
		removed += h.OldCount
	}
	return added, removed
}

var (
	daysAgo   = regexp.MustCompile(`^(\d+) days? ago$`)
	hoursAgo  = regexp.MustCompile(`^(\d+|an?) (hour|minute)s? ago$`)
	clockTime = regexp.MustCompile(`^([01]?\d|2[0-3]):([0-5]\d)$`)
)

func dateCutoff(query string, now time.Time) (time.Time, bool) {
	query = strings.ToLower(strings.TrimSpace(query))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	endOf := func(days int) (time.Time, bool) { return today.AddDate(0, 0, 1-days), true }
	switch query {
	case "today":
		return endOf(0)
	case "yesterday":
		return endOf(1)
	case "last week", "a week ago":
		return endOf(7)
	case "last month", "a month ago":
		return endOf(30)
	case "this morning":
		return today.Add(12 * time.Hour), true
	case "this afternoon":
		return today.Add(18 * time.Hour), true
	}
	if m := hoursAgo.FindStringSubmatch(query); m != nil {
		n, err := strconv.Atoi(m[1])
		if err != nil {
			n = 1
		}
		unit := time.Hour
		if m[2] == "minute" {
			unit = time.Minute
		}
		return now.Add(-time.Duration(n) * unit), true
	}
	if m := clockTime.FindStringSubmatch(query); m != nil {
		hour, _ := strconv.Atoi(m[1])
		minute, _ := strconv.Atoi(m[2])
		at := today.Add(time.Duration(hour)*time.Hour + time.Duration(minute+1)*time.Minute)
		if at.After(now) {
			at = at.AddDate(0, 0, -1)
		}
		return at, true
	}
	if m := daysAgo.FindStringSubmatch(query); m != nil {
		n, _ := strconv.Atoi(m[1])
		return endOf(n)
	}
	for back := 1; back <= 7; back++ {
		if day := today.AddDate(0, 0, -back); strings.ToLower(day.Weekday().String()) == query {
			return endOf(back)
		}
	}
	return time.Time{}, false
}

func (v *version) label(now time.Time) string {
	if v.saves > 1 {
		return sittingSpan(now, v.start, v.At) + " · " + strconv.Itoa(v.saves) + " saves (Tab)"
	}
	if !v.local {
		return v.When + " · commit" + strings.TrimPrefix(v.Label, v.When)
	}
	return v.Label
}

func sittingSpan(now, from, to time.Time) string {
	start, end := gitstate.VersionTime(now, from), gitstate.VersionTime(now, to)
	if day := strings.TrimSuffix(start, from.In(now.Location()).Format("15:04")); strings.HasPrefix(end, day) {
		return start + "–" + strings.TrimPrefix(end, day)
	}
	return start + " – " + end
}

func (v *version) matches(query string) bool {
	return strings.Contains(strings.ToLower(v.Label), query) || strings.Contains(strings.ToLower(v.text), query)
}

func (v *version) sitting() *version {
	if v.parent != nil {
		return v.parent
	}
	return v
}

func countWords(rows []*version) { countChanges(rows, false) }

func countChanges(rows []*version, code bool) {
	for i, v := range rows {
		if i >= versionWordLimit || !v.loaded {
			return
		}
		if i+1 >= len(rows) || !rows[i+1].loaded {
			return
		}
		v.words = changeSize(rows[i+1].text, v.text, code)
	}
}

func changeSize(older, newer string, code bool) string {
	if code {
		added, removed := lineChange(older, newer)
		return "+" + strconv.Itoa(added) + " / −" + strconv.Itoa(removed) + " lines"
	}
	added, removed := wordChange(older, newer)
	return "+" + strconv.Itoa(added) + " / −" + strconv.Itoa(removed) + " words"
}

func lineChange(older, newer string) (added, removed int) {
	for _, h := range gitstate.DiffLines(gitstate.SplitText([]byte(older)).Lines, gitstate.SplitText([]byte(newer)).Lines) {
		added += h.NewCount
		removed += h.OldCount
	}
	return added, removed
}

func wordsHint(older, newer string, saves int) string {
	added, removed := wordChange(older, newer)
	hint := "+" + strconv.Itoa(added) + " / −" + strconv.Itoa(removed) + " words"
	switch {
	case older == newer:
		hint = "same text"
	case added == 0 && removed == 0:
		hint = "spacing only"
	}
	if saves > 1 {
		hint += " over " + strconv.Itoa(saves) + " saves"
	}
	return hint
}

func (p *Plugin) pickVersion(d plugin.Document, versions []*version, query string) {
	if len(versions) == 0 {
		p.explainNoVersions(d)
		return
	}
	slices.SortStableFunc(versions, func(a, b *version) int { return b.At.Compare(a.At) })
	rows := sittings(versions)
	now := time.Now()
	open := map[*version]bool{}
	items := func(q string) []plugin.PickItem { return buildVersionPickItems(rows, open, now, q) }

	var actions []plugin.PickAction
	for _, offer := range p.versionOffers() {
		actions = append(actions, offer.Action)
	}
	var picker plugin.Picker
	toggle := plugin.PickKey{Key: "tab", Stay: true, Run: func(item plugin.PickItem) {
		v := item.Data.(*version).sitting()
		if len(v.others) == 0 {
			return
		}
		open[v] = !open[v]
		picker.SetItems(items(picker.Query()))
	}}
	picker = p.h.Pick(plugin.PickOptions{
		Title: "Compare " + d.Name() + " with", Keys: []plugin.PickKey{toggle}, Placeholder: "Pick an earlier version, type words it contained, or a day like yesterday",
		Query: query, Items: items(query), Unfiltered: true, Actions: actions, EmptyText: "No version matches that", WrapPreview: true,
		OnQuery:  func(query string, picker plugin.Picker) { picker.SetItems(items(query)) },
		Preview:  previewVersionItem,
		OnAccept: func(item plugin.PickItem) { p.compareWithVersion(d, item.Data.(*version)) },
	})
	picker.SetBusy(true)
	current := gitstate.SplitText(d.Buffer().Bytes()).Lines
	loading := flattenVersionRows(rows)
	plugin.Async(p.h, func() ([]string, error) {
		return loadVersionTexts(loading), nil
	}, func(texts []string, _ error) {
		for i, v := range loading {
			v.text, v.loaded = texts[i], true
		}
		rows = keepChanged(rows, current)
		countChanges(rows, !d.Markdown().IsMarkdown())
		picker.SetItems(items(picker.Query()))
		picker.SetBusy(false)
	})
}

func buildVersionPickItems(rows []*version, open map[*version]bool, now time.Time, query string) []plugin.PickItem {
	cutoff, dated := dateCutoff(query, now)
	query = strings.ToLower(strings.TrimSpace(query))
	searching := !dated && query != ""
	var out []plugin.PickItem
	for _, v := range rows {
		if dated && !v.At.Before(cutoff) {
			continue
		}
		var shown []*version
		for _, save := range v.others {
			if open[v] || searching && save.matches(query) {
				shown = append(shown, save)
			}
		}
		if searching && !v.matches(query) && len(shown) == 0 {
			continue
		}
		section := history.Day(now, v.At)
		out = append(out, plugin.PickItem{Label: v.label(now), Section: section, Hint: v.words, Data: v})
		for _, save := range shown {
			out = append(out, plugin.PickItem{Label: "  " + save.label(now), Section: section, Hint: save.words, Data: save})
		}
	}
	return out
}

func previewVersionItem(item plugin.PickItem) []string {
	v := item.Data.(*version)
	if !v.loaded {
		return []string{"Loading…"}
	}
	return versionLines(v.text)
}

func flattenVersionRows(rows []*version) []*version {
	loading := slices.Clone(rows)
	for _, v := range rows {
		loading = append(loading, v.others...)
	}
	return loading
}

func loadVersionTexts(loading []*version) []string {
	texts := make([]string, len(loading))
	for i, v := range loading {
		if i >= versionTextLimit && !v.local {
			continue
		}
		data, _ := v.Load()
		texts[i] = string(data)
	}
	return texts
}

func keepChanged(rows []*version, current []string) []*version {
	var committed [][]string
	for _, v := range rows {
		if !v.local && v.loaded && v.text != "" {
			committed = append(committed, gitstate.SplitText([]byte(v.text)).Lines)
		}
	}
	redundant := func(v *version) bool {
		if v.reason.Pulled() {
			return false
		}
		lines := gitstate.SplitText([]byte(v.text)).Lines
		if slices.Equal(lines, current) {
			return true
		}
		return v.local && slices.ContainsFunc(committed, func(c []string) bool { return slices.Equal(c, lines) })
	}
	var kept []*version
	for _, v := range rows {
		saves := slices.DeleteFunc(append([]*version{v}, v.others...), redundant)
		if len(saves) == 0 {
			continue
		}
		head := saves[0]
		head.parent, head.others, head.saves, head.start = nil, saves[1:], len(saves), saves[len(saves)-1].began()
		for _, save := range head.others {
			save.parent = head
		}
		kept = append(kept, head)
	}
	return kept
}

func versionLines(text string) []string {
	lines := strings.Split(text, "\n")
	return lines[:min(len(lines), 40)]
}

func (p *Plugin) explainNoVersions(d plugin.Document) {
	text := d.Name() + " has no earlier versions yet: MDO keeps one each time the note is saved."
	if !p.h.KeepsVersions() {
		text = d.Name() + " has no earlier versions: version history is off (Preferences ▸ This Folder)."
	}
	for _, offer := range p.versionOffers() {
		p.h.ToastWithAction(plugin.ToastInfo, text+" "+offer.Toast, plugin.ToastAction{Label: offer.Label, Run: offer.Action.Run})
		return
	}
	p.h.Toast(plugin.ToastInfo, text)
}

func (p *Plugin) compareWithVersion(d plugin.Document, v *version) {
	if v.loaded && v.text != "" {
		p.openVersion(d, v, v.text)
		return
	}
	done := p.h.Busy("Loading the version from " + v.When + "…")
	plugin.Async(p.h, v.Load, func(data []byte, err error) {
		done()
		if err != nil {
			p.h.Toast(plugin.ToastError, "Could not load the version from "+v.When+": "+plugin.ErrorReason(err))
			return
		}
		p.openVersion(d, v, string(data))
	})
}

func (p *Plugin) openVersion(d plugin.Document, v *version, before string) {
	p.h.OpenCompare(plugin.CompareRequest{Title: d.Name(), BeforeLabel: v.When, AfterLabel: "Now", Before: before, Doc: d, Restore: true})
}
