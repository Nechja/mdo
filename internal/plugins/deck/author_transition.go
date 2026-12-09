package deck

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

var transitionDescriptions = map[string]string{
	"wipe":        "a soft edge sweeps across",
	"fade":        "cross-fades through the background",
	"slide-left":  "pushes in from the right",
	"slide-right": "pushes in from the left",
	"slide-up":    "rises from the bottom",
	"push":        "the same as slide-left",
	"dissolve":    "dissolves cell by cell",
	"zoom":        "grows out of the centre",
	"typewriter":  "types itself in",
	"matrix":      "green code rain resolves into the slide",
	"hack":        "scrambled characters decrypt into place",
	"glitch":      "a burst of digital noise",
	"none":        "cuts straight to the slide",
}

var easingDescriptions = map[string]string{
	"linear":      "constant speed",
	"ease":        "gentle start and finish",
	"ease-in":     "starts slow, ends fast",
	"ease-out":    "starts fast, settles gently",
	"ease-in-out": "slow, fast, slow",
}

func transitionDescription(name string) string { return transitionDescriptions[name] }

func durationText(d time.Duration) string {
	if d%time.Second == 0 {
		return itoa(int(d/time.Second)) + "s"
	}
	return itoa(int(d/time.Millisecond)) + "ms"
}

func transitionSummary(value string) string {
	t, problem := slide.ParseTransition(value)
	if problem != "" {
		return problem
	}
	if t.Name == "none" {
		return "no animation"
	}
	return durationText(t.Duration) + " " + t.Easing
}

func transitionModifier(w string) bool {
	if slices.Contains(slide.EasingNames(), w) {
		return true
	}
	_, problem := slide.ParseTransition("fade " + w)
	return problem == ""
}

func splitTransitionQuery(query string) (name string, extras []string, problem string) {
	words := strings.Fields(strings.ToLower(query))
	if len(words) > 0 && !transitionModifier(words[0]) {
		name, words = words[0], words[1:]
	}
	for _, w := range words {
		if transitionModifier(w) {
			extras = append(extras, w)
			continue
		}
		if problem == "" {
			problem = strconv.Quote(w) + " is not a duration or easing, try 400ms or ease-out"
		}
	}
	return name, extras, problem
}

func transitionItems(query, current string) []plugin.PickItem {
	name, extras, problem := splitTransitionQuery(query)
	names := slide.TransitionNames()
	suffix := strings.Join(extras, " ")
	var items []plugin.PickItem
	add := func(n string, positions []int) {
		value := strings.TrimSpace(n + " " + suffix)
		item := plugin.PickItem{Label: value, Detail: transitionDescription(n), Hint: transitionSummary(value), Icon: icons.Deck, HasIcon: true, Positions: positions, Data: value}
		if strings.EqualFold(value, current) || suffix == "" && strings.EqualFold(n, current) {
			item.Current = true
		}
		items = append(items, item)
	}
	if name == "" {
		for _, n := range names {
			add(n, nil)
		}
	} else {
		for _, r := range fuzzy.RankFunc(name, len(names), func(i int) string { return names[i] }, len(names)) {
			add(names[r.Index], r.Positions)
		}
	}
	if problem != "" && len(items) > 0 {
		items[0].Detail = problem
	}
	if name == "" && suffix == "" {
		items = append(items, plugin.PickItem{Label: "default", Detail: "use the deck's transition", Icon: icons.Deck, HasIcon: true, Data: "", Current: current == ""})
	}
	return items
}

func (p *Plugin) slideDirectiveValue(d plugin.Document, k int, keys ...string) string {
	st := p.fresh(d)
	if !p.validSlide(st, k) {
		return ""
	}
	if line, parts, ok := p.slideDirectiveLine(d, st, k, keys...); ok {
		return strings.TrimSpace(st.lines[line][parts.valueStart:parts.valueEnd])
	}
	return ""
}

func (a *author) pickTransition(d plugin.Document) {
	target, ok := a.p.targetSlide(d, d.Buffer().Cursor().Line)
	if !ok {
		return
	}
	a.pickTransitionWith(d, target, a.p.openLivePreview(d))
}

func (a *author) pickTransitionAt(d plugin.Document, line int) {
	target, ok := a.p.targetSlide(d, line)
	if !ok {
		return
	}
	a.pickTransitionWith(d, target, a.p.openLivePreview(d))
}

func (a *author) pickTransitionWith(d plugin.Document, target slideTarget, lp *livePreview) {
	p := a.p
	current := p.slideDirectiveValue(d, target.k, "_transition")
	deck := p.styleOf(p.fresh(d), target.k).Value(slide.KeyTransition)
	replay := func(value string) {
		if value == "" {
			value = deck
		}
		if value == "" {
			value = slide.DefaultTransition
		}
		lp.show(stagePreview{Transition: value})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Slide Transition", Placeholder: "fade, or fade 800ms ease-in-out", Items: transitionItems("", current), Unfiltered: true,
		OnQuery: func(query string, picker plugin.Picker) {
			picker.SetItems(transitionItems(query, current))
		},
		OnHighlight: func(item plugin.PickItem) {
			value, _ := item.Data.(string)
			replay(value)
		},
		OnAccept: func(item plugin.PickItem) {
			value, _ := item.Data.(string)
			lp.close()
			p.setSlideDirectiveAt(d, target.k, "_transition", value, value == "", "_transition")
		},
		OnCancel: lp.close,
	})
}
