package spell

import corespell "mdoffice/internal/core/spell"

const learnBatch = 400

type suggestionCache struct {
	rev      uint64
	top      map[string]string
	learning bool
}

func (p *Plugin) cachedSuggestions() map[string]string {
	if rev := p.checker.Revision(); p.suggested.top == nil || p.suggested.rev != rev {
		p.suggested.rev, p.suggested.top = rev, map[string]string{}
	}
	return p.suggested.top
}

func (p *Plugin) topSuggestion(word string) string { return p.cachedSuggestions()[word] }

func (p *Plugin) unknownWords() []string {
	known := p.cachedSuggestions()
	seen := map[string]bool{}
	var words []string
	for _, st := range p.docs {
		for i := range st.entries {
			for _, m := range st.entries[i].issues {
				if _, ok := known[m.Word]; ok || seen[m.Word] {
					continue
				}
				seen[m.Word] = true
				words = append(words, m.Word)
				if len(words) == learnBatch {
					return words
				}
			}
		}
	}
	return words
}

func (p *Plugin) learnSuggestions() {
	if p.suggested.learning || !p.ready() {
		return
	}
	words := p.unknownWords()
	if len(words) == 0 {
		return
	}
	p.suggested.learning = true
	checker, rev := p.checker, p.checker.Revision()
	p.h.Go(func() any { return firstSuggestions(checker, words) }, func(result any) {
		p.suggested.learning = false
		if rev == p.checker.Revision() {
			known := p.cachedSuggestions()
			for word, top := range result.(map[string]string) {
				known[word] = top
			}
			p.revision++
			p.h.Redraw()
		}
		p.learnSuggestions()
	})
}

func firstSuggestions(checker *corespell.Checker, words []string) map[string]string {
	out := make(map[string]string, len(words))
	for _, word := range words {
		out[word] = ""
		if found := checker.Suggest(word, 1); len(found) > 0 {
			out[word] = found[0]
		}
	}
	return out
}
