package proofing

import (
	"sort"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/ports"
)

type llmError struct {
	wrong string
	fixes []string
}

type llmCase struct {
	name   string
	text   string
	errors []llmError
	keep   []string
}

func wrong(fragment string, fixes ...string) llmError { return llmError{wrong: fragment, fixes: fixes} }

var llmCorpus = []llmCase{
	{name: "note agreement", text: "I has three meetings tomorrow, so I will be late for lunch.",
		errors: []llmError{wrong("I has", "I have")}},
	{name: "email their", text: "Hi Sam, thanks for the update. Their going to send the invoice on Friday, so please check it when it arrives.",
		errors: []llmError{wrong("Their going", "They're going", "They are going")}},
	{name: "its trap", text: "The new printer works fine, but its paper tray is stuck again. Its not a big deal though.",
		errors: []llmError{wrong("Its not", "It's not", "It is not")}},
	{name: "should of", text: "We should of booked the room earlier; now every slot is taken.",
		errors: []llmError{wrong("should of", "should have", "should've")}},
	{name: "missing article", text: "Please send me copy of the contract before the meeting.",
		errors: []llmError{wrong("me copy", "me a copy")}},
	{name: "tense", text: "Yesterday I go to the dentist, and the appointment took only twenty minutes.",
		errors: []llmError{wrong("I go", "I went")}},
	{name: "list of items", text: "The list of action items are on the shared drive.",
		errors: []llmError{wrong("items are", "items is", "list of action items is")}},
	{name: "comma splice", text: "The deadline moved to Monday, we still need the budget numbers.",
		errors: []llmError{wrong("Monday, we", "Monday; we", "Monday. We", "Monday, but we", "Monday, and we", "Monday, so we")}},
	{name: "run-on", text: "I finished the slides I sent them to Maria and she said they look great.",
		errors: []llmError{wrong("slides I sent", "slides. I sent", "slides and I sent", "slides, and I sent", "slides; I sent", "slides and sent", "slides, then sent")}},
	{name: "effect", text: "The new policy will effect everyone in the department starting next month.",
		errors: []llmError{wrong("effect", "affect")}},
	{name: "than then", text: "First we review the draft, than we send it to legal.",
		errors: []llmError{wrong("than", "then")}},
	{name: "your", text: "Let me know if your coming to the party on Saturday.",
		errors: []llmError{wrong("your coming", "you're coming", "you are coming")}},
	{name: "too", text: "The coffee was to hot to drink, so I waited a few minutes.",
		errors: []llmError{wrong("to hot", "too hot")}},
	{name: "a an", text: "She gave an presentation about the quarterly results.",
		errors: []llmError{wrong("an presentation", "a presentation")}},
	{name: "each have", text: "Each of the managers have approved the plan.",
		errors: []llmError{wrong("have approved", "has approved")}},
	{name: "there their", text: "The interns forgot there laptops in the conference room.",
		errors: []llmError{wrong("there laptops", "their laptops")}},
	{name: "has went", text: "He has went to the warehouse twice this week.",
		errors: []llmError{wrong("has went", "has gone", "went")}},
	{name: "double negative", text: "We don't need no extra chairs for the workshop.",
		errors: []llmError{wrong("no extra", "any extra", "We need no extra")}},
	{name: "loose", text: "If we don't hurry, we will loose the reservation.",
		errors: []llmError{wrong("loose", "lose")}},
	{name: "it's possessive", text: "The company announced it's new logo on Tuesday.",
		errors: []llmError{wrong("it's new", "its new")}},
	{name: "two errors", text: "The results was better then expected, and everyone was relieved.",
		errors: []llmError{wrong("results was", "results were"), wrong("then expected", "than expected")}},
	{name: "long email", text: "Hi everyone, just a quick reminder that the office will be closed on Monday. If you needs access, please contact facilities before Friday. Also, the kitchen fridge will be cleaned on Thursday, so take you're food home.",
		errors: []llmError{wrong("you needs", "you need"), wrong("you're food", "your food")}},
	{name: "blog more better", text: "When I started running, I could barely finish a mile. Now I run five miles most mornings, and I feel more better than ever.",
		errors: []llmError{wrong("more better", "better", "much better")}},

	{name: "clean report", text: "The quarterly report is attached. Revenue grew by eight percent, mostly because of strong sales in the northern region. Let me know if you have any questions."},
	{name: "clean minutes", text: "Attendees: Priya, Tom, and Lena. We agreed to move the launch to March and to review the budget again next week."},
	{name: "clean blog", text: "Learning to bake bread taught me patience. The dough needs time, and rushing it only makes things worse."},
	{name: "clean its", text: "The cat licked its paw and went back to sleep. It's been a quiet afternoon."},
	{name: "clean except", text: "Everyone except Tom accepted the invitation, and the dinner was a success."},
	{name: "clean groceries", text: "Groceries for the weekend: eggs, milk, spinach, and a loaf of rye bread."},

	{name: "md front matter", text: "---\ntitle: weekly notes\ntags: [work, draft]\n---\n# Weekly notes\n\nThe deploy go smoothly on Tuesday.",
		errors: []llmError{wrong("deploy go", "deploy went", "deploy goes")},
		keep:   []string{"---\ntitle: weekly notes\ntags: [work, draft]\n---\n# Weekly notes\n"}},
	{name: "md code and link", text: "Run `npm install --save-dev` before you start, and read the [setup guide](https://example.com/docs/setup_guide.html) first. The script dont work on Windows yet.",
		errors: []llmError{wrong("script dont", "script doesn't", "script does not")},
		keep:   []string{"`npm install --save-dev`", "[setup guide](https://example.com/docs/setup_guide.html)"}},
	{name: "md table", text: "| Name | Role | Status |\n|------|------|--------|\n| Ana  | lead | done   |\n| Ben  | dev  | wip    |\n\nThe table above show who owns each task.",
		errors: []llmError{wrong("above show", "above shows")},
		keep:   []string{"| Name | Role | Status |\n|------|------|--------|\n| Ana  | lead | done   |\n| Ben  | dev  | wip    |\n"}},
	{name: "md tasks", text: "- [ ] email the [[Project Apollo]] team about the the budget\n- [x] fix login bug #urgent\n- call the landlord about the heating",
		errors: []llmError{wrong("the the", "the")},
		keep:   []string{"- [ ] ", "[[Project Apollo]]", "- [x] ", "#urgent", "\n- "}},
	{name: "md code block", text: "Here is the config we use:\n\n```yaml\nretries: 3\ntimout: 30\n```\n\nEverything else are default values.",
		errors: []llmError{wrong("else are", "else is", "Everything else uses")},
		keep:   []string{"```yaml\nretries: 3\ntimout: 30\n```"}},
	{name: "md clean", text: "See [[Meeting Notes 2024-03-01]] and the `README.md` for details. Use **bold** for warnings and _italics_ for names.",
		keep: []string{"[[Meeting Notes 2024-03-01]]", "`README.md`", "**bold**", "_italics_"}},
	{name: "md quote", text: "> Note: the API key are stored in `~/.config/app/key` on every machine.",
		errors: []llmError{wrong("key are", "key is", "keys are")},
		keep:   []string{"> ", "`~/.config/app/key`"}},
	{name: "cjk emoji", text: "会議メモ 📝👩‍💻: The designers is happy with the new colours 🎨.",
		errors: []llmError{wrong("designers is", "designers are")},
		keep:   []string{"会議メモ 📝👩‍💻:", "🎨."}},
	{name: "cjk trip", text: "Tokyo trip 東京 ✈️ — we was planning to visit the museum on Sunday.",
		errors: []llmError{wrong("we was", "we were")},
		keep:   []string{"Tokyo trip 東京 ✈️ —"}},
}

type llmScore struct {
	expected, found, issues, truePositives int
	cleanIssues, syntaxHits, badSpans      int
	fixesApplied, fixesRight, keepBroken   int
	misses, falsePositives, wrongFixes     []string
	syntax                                 []string
}

func (s llmScore) recall() float64 {
	if s.expected == 0 {
		return 1
	}
	return float64(s.found) / float64(s.expected)
}

func (s llmScore) precision() float64 {
	if s.issues == 0 {
		return 1
	}
	return float64(s.truePositives) / float64(s.issues)
}

type placedCase struct {
	llmCase
	offset int
}

func corpusDocument(cases []llmCase) (string, []placedCase) {
	var b strings.Builder
	placed := make([]placedCase, 0, len(cases))
	for i, c := range cases {
		if i > 0 {
			b.WriteString("\n\n")
		}
		placed = append(placed, placedCase{c, b.Len()})
		b.WriteString(c.text)
	}
	return b.String(), placed
}

func overlaps(a0, a1, b0, b1 int) bool { return a0 < b1 && b0 < a1 }

func scoreCorpus(doc string, placed []placedCase, issues []ports.GrammarIssue) llmScore {
	var s llmScore
	sort.Slice(issues, func(i, j int) bool { return issues[i].Start < issues[j].Start })
	for _, pc := range placed {
		start, end := pc.offset, pc.offset+len(pc.text)
		var mine []ports.GrammarIssue
		for _, is := range issues {
			if is.Start >= start && is.End <= end {
				mine = append(mine, ports.GrammarIssue{Start: is.Start - start, End: is.End - start, Message: is.Message, Replacement: is.Replacement})
			}
		}
		s.add(pc.llmCase, mine)
	}
	return s
}

func (s *llmScore) add(c llmCase, issues []ports.GrammarIssue) {
	type rng struct{ start, end int }
	errs := make([]rng, len(c.errors))
	for i, e := range c.errors {
		at := strings.Index(c.text, e.wrong)
		errs[i] = rng{at, at + len(e.wrong)}
	}
	var keeps []rng
	for _, k := range c.keep {
		at := strings.Index(c.text, k)
		keeps = append(keeps, rng{at, at + len(k)})
	}
	s.expected += len(c.errors)
	if len(c.errors) == 0 {
		s.cleanIssues += len(issues)
	}
	hit := make([]bool, len(c.errors))
	for _, is := range issues {
		s.issues++
		if is.Start < 0 || is.End > len(c.text) || !utf8.ValidString(c.text[is.Start:is.End]) {
			s.badSpans++
			continue
		}
		matched := false
		for i, e := range errs {
			if overlaps(is.Start, is.End, e.start, e.end) {
				matched, hit[i] = true, true
			}
		}
		syntax := false
		for _, k := range keeps {
			if overlaps(is.Start, is.End, k.start, k.end) && !protectedProse(c.text, is, k.start, k.end) {
				syntax = true
			}
		}
		if syntax {
			s.syntaxHits++
			s.syntax = append(s.syntax, c.name+": "+quote(c.text[is.Start:is.End])+" → "+quote(is.Replacement))
		}
		if matched {
			s.truePositives++
		} else {
			s.falsePositives = append(s.falsePositives, c.name+": "+quote(c.text[is.Start:is.End])+" → "+quote(is.Replacement)+" ("+is.Message+")")
		}
	}
	for i, h := range hit {
		if h {
			s.found++
		} else {
			s.misses = append(s.misses, c.name+": "+quote(c.errors[i].wrong))
		}
	}
	fixed, applied := applyIssues(c.text, issues)
	s.fixesApplied += applied
	for _, k := range c.keep {
		if !strings.Contains(fixed, k) {
			s.keepBroken++
		}
	}
	for i, e := range c.errors {
		if !hit[i] {
			continue
		}
		ok := false
		for _, f := range e.fixes {
			ok = ok || strings.Contains(fixed, f)
		}
		if ok && !strings.Contains(fixed, e.wrong) || ok && strings.Contains(strings.Join(e.fixes, "\x00"), e.wrong) {
			s.fixesRight++
		} else {
			s.wrongFixes = append(s.wrongFixes, c.name+": "+quote(e.wrong)+" became "+quote(excerptAround(fixed, e)))
		}
	}
}

func protectedProse(text string, is ports.GrammarIssue, start, end int) bool {
	inner := text[max(is.Start, start):min(is.End, end)]
	return !strings.ContainsAny(inner, "`|[]()#*_>-:") && strings.Contains(is.Replacement, strings.TrimSpace(inner))
}

func applyIssues(text string, issues []ports.GrammarIssue) (string, int) {
	var b strings.Builder
	last, applied := 0, 0
	for _, is := range issues {
		if is.Start < last || is.End > len(text) {
			continue
		}
		b.WriteString(text[last:is.Start])
		b.WriteString(is.Replacement)
		last = is.End
		applied++
	}
	b.WriteString(text[last:])
	return b.String(), applied
}

func excerptAround(fixed string, e llmError) string {
	for _, f := range e.fixes {
		if strings.Contains(fixed, f) {
			return f
		}
	}
	if len(fixed) > 80 {
		return fixed[:80] + "…"
	}
	return fixed
}

func quote(s string) string { return "“" + s + "”" }
