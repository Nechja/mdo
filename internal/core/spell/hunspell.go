package spell

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

var neverMatch = regexp.MustCompile(`\A\z.`)

type affixRule struct {
	flag  string
	strip string
	cond  *regexp.Regexp
	cross bool
	next  []string
}

type stemEntry struct {
	pat   int
	flags []string
}

type affixed struct {
	words     map[string][]stemEntry
	suffixes  map[string][]affixRule
	prefixes  map[string][]affixRule
	needAffix string
	compound  string
	forbidden string
	iconv     *strings.Replacer
	joins     compounding
}

type compounding struct {
	flag, begin, middle, end string
	min                      int
	rules                    [][]ruleStep
}

type ruleStep struct {
	flag  string
	many  bool
	maybe bool
}

type hunspellFormat struct {
	flags   string
	aliases [][]string
}

var byteOrderMark = []byte{0xEF, 0xBB, 0xBF}

var ErrNoDictionary = errors.New("no dictionary")

func parseHunspell(aff, dic []byte) (*affixed, []string, error) {
	aff, dic = bytes.TrimPrefix(aff, byteOrderMark), bytes.TrimPrefix(dic, byteOrderMark)
	decode, err := decoderFor(aff)
	if err != nil {
		return nil, nil, err
	}
	a := &affixed{words: map[string][]stemEntry{}, suffixes: map[string][]affixRule{}, prefixes: map[string][]affixRule{}}
	format, err := parseAffixFile(a, decode(aff))
	if err != nil {
		return nil, nil, err
	}
	stems := parseDicEntries(a, format, decode(dic))
	if len(a.words) == 0 {
		return nil, nil, errors.New("has no words")
	}
	return a, stems, nil
}

func parseAffixFile(a *affixed, text string) (hunspellFormat, error) {
	format := hunspellFormat{flags: "char"}
	conds := map[string]*regexp.Regexp{}
	var iconv []string
	ruleHeaderUsed := false
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		fields := strings.Fields(lines[i])
		if len(fields) > 0 && fields[0] == "COMPLEXPREFIXES" {
			return format, errors.New("is written right to left, which mdo can't read yet")
		}
		if len(fields) < 2 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		switch fields[0] {
		case "FLAG":
			switch fields[1] {
			case "long", "num", "UTF-8":
				format.flags = fields[1]
			default:
				return format, fmt.Errorf("uses flags of type %q, which mdo can't read", fields[1])
			}
		case "NEEDAFFIX", "PSEUDOROOT":
			a.needAffix = fields[1]
		case "ONLYINCOMPOUND":
			a.compound = fields[1]
		case "FORBIDDENWORD":
			a.forbidden = fields[1]
		case "COMPOUNDFLAG":
			a.joins.flag = fields[1]
		case "COMPOUNDBEGIN":
			a.joins.begin = fields[1]
		case "COMPOUNDMIDDLE":
			a.joins.middle = fields[1]
		case "COMPOUNDEND", "COMPOUNDLAST":
			a.joins.end = fields[1]
		case "COMPOUNDMIN":
			if n, err := strconv.Atoi(fields[1]); err == nil && n > 0 {
				a.joins.min = n
			}
		case "COMPOUNDRULE":
			if _, err := strconv.Atoi(fields[1]); err == nil && len(a.joins.rules) == 0 && !ruleHeaderUsed {
				ruleHeaderUsed = true
				continue
			}
			if rule := parseRule(fields[1]); len(rule) > 0 {
				a.joins.rules = append(a.joins.rules, rule)
			}
		case "ICONV":
			if len(fields) >= 3 {
				iconv = append(iconv, fields[1], fields[2])
			}
		case "AF":
			if _, err := strconv.Atoi(fields[1]); err == nil && len(format.aliases) == 0 {
				continue
			}
			format.aliases = append(format.aliases, format.split(fields[1]))
		case "SFX", "PFX":
			i = parseAffixBlock(a, &format, conds, lines, i, fields)
		}
	}
	if len(iconv) > 0 {
		a.iconv = strings.NewReplacer(iconv...)
	}
	return format, nil
}

func parseAffixBlock(a *affixed, format *hunspellFormat, conds map[string]*regexp.Regexp, lines []string, i int, fields []string) int {
	if len(fields) < 4 {
		return i
	}
	count, err := strconv.Atoi(fields[3])
	if err != nil || len(fields) > 4 && !strings.HasPrefix(fields[4], "#") {
		return i
	}
	prefix, cross := fields[0] == "PFX", fields[2] == "Y"
	for n := 0; n < count && i+1 < len(lines); n++ {
		i++
		r := strings.Fields(lines[i])
		if len(r) < 4 || r[0] != fields[0] {
			continue
		}
		rule := affixRule{flag: r[1], cross: cross}
		if r[2] != "0" {
			rule.strip = strings.ToLower(r[2])
		}
		add, next, _ := strings.Cut(r[3], "/")
		if add == "0" {
			add = ""
		}
		if next != "" {
			rule.next = format.flagsOf(next)
		}
		cond := "."
		if len(r) > 4 {
			cond = r[4]
		}
		rule.cond = condition(conds, cond, prefix)
		add = strings.ToLower(add)
		if prefix {
			a.prefixes[add] = append(a.prefixes[add], rule)
		} else {
			a.suffixes[add] = append(a.suffixes[add], rule)
		}
	}
	return i
}

func parseDicEntries(a *affixed, format hunspellFormat, text string) []string {
	var stems []string
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if n == 0 || line == "" || line[0] == '\t' || line[0] == '#' {
			continue
		}
		if tab := strings.IndexByte(line, '\t'); tab >= 0 {
			line = line[:tab]
		}
		word, flags := splitEntry(line)
		if word == "" {
			continue
		}
		e := stemEntry{pat: patternOf(word), flags: format.entryFlags(flags)}
		if a.has(e, a.forbidden) {
			continue
		}
		low := strings.ToLower(word)
		a.words[low] = append(a.words[low], e)
		if !a.has(e, a.needAffix) && !a.has(e, a.compound) {
			stems = append(stems, word)
		}
	}
	return stems
}

func splitEntry(line string) (word, flags string) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '/':
			flags := strings.Fields(line[i+1:])
			if len(flags) == 0 {
				return strings.ReplaceAll(line[:i], `\/`, "/"), ""
			}
			return strings.ReplaceAll(line[:i], `\/`, "/"), flags[0]
		case ' ':
			if i > 0 {
				return line[:i], ""
			}
		}
	}
	return strings.ReplaceAll(line, `\/`, "/"), ""
}

func (f hunspellFormat) entryFlags(s string) []string {
	if len(f.aliases) > 0 {
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= len(f.aliases) {
			return f.aliases[n-1]
		}
	}
	return f.split(s)
}

func (f hunspellFormat) flagsOf(s string) []string { return f.entryFlags(s) }

func (f hunspellFormat) split(s string) []string {
	if s == "" {
		return nil
	}
	switch f.flags {
	case "num":
		return strings.Split(s, ",")
	case "long":
		runes := []rune(s)
		out := make([]string, 0, len(runes)/2)
		for i := 0; i+1 < len(runes); i += 2 {
			out = append(out, string(runes[i:i+2]))
		}
		return out
	}
	out := make([]string, 0, utf8.RuneCountInString(s))
	for _, r := range s {
		out = append(out, string(r))
	}
	return out
}

func condition(cache map[string]*regexp.Regexp, cond string, prefix bool) *regexp.Regexp {
	if cond == "." {
		return nil
	}
	key := cond
	if prefix {
		key = "^" + cond
	}
	if re, ok := cache[key]; ok {
		return re
	}
	var b strings.Builder
	inSet := false
	for _, r := range cond {
		switch {
		case r == '[':
			inSet = true
			b.WriteRune(r)
		case r == ']':
			inSet = false
			b.WriteRune(r)
		case r == '.' && !inSet:
			b.WriteRune(r)
		case r == '^' && inSet:
			b.WriteRune(r)
		default:
			b.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	pattern := "(?i)" + b.String() + "$"
	if prefix {
		pattern = "(?i)^" + b.String()
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		re = neverMatch
	}
	cache[key] = re
	return re
}

func decoderFor(aff []byte) (func([]byte) string, error) {
	set := "ISO8859-1"
	for _, line := range strings.Split(string(aff), "\n") {
		if fields := strings.Fields(line); len(fields) >= 2 && fields[0] == "SET" {
			set = strings.ToUpper(fields[1])
			break
		}
	}
	switch set {
	case "UTF-8", "UTF8":
		return func(b []byte) string { return string(b) }, nil
	case "ISO8859-1", "ISO-8859-1", "ISO8859-15", "ISO-8859-15":
		latin9 := strings.HasSuffix(set, "15")
		return func(b []byte) string { return latin1(b, latin9) }, nil
	}
	return nil, fmt.Errorf("uses the %s character set, which mdo can't read", set)
}

var latin9 = map[byte]rune{0xA4: '€', 0xA6: 'Š', 0xA8: 'š', 0xB4: 'Ž', 0xB8: 'ž', 0xBC: 'Œ', 0xBD: 'œ', 0xBE: 'Ÿ'}

func latin1(b []byte, nine bool) string {
	var sb strings.Builder
	sb.Grow(len(b) + len(b)/8)
	for _, c := range b {
		if r, ok := latin9[c]; nine && ok {
			sb.WriteRune(r)
			continue
		}
		sb.WriteRune(rune(c))
	}
	return sb.String()
}

func (a *affixed) has(e stemEntry, flag string) bool {
	if flag == "" {
		return false
	}
	for _, f := range e.flags {
		if f == flag {
			return true
		}
	}
	return false
}

func (a *affixed) stem(low string, pat int, need ...string) bool {
	for _, e := range a.words[low] {
		if !accepts(1<<e.pat, pat) && !(e.pat == patMixed && pat == patUpper) || a.has(e, a.compound) {
			continue
		}
		ok := len(need) > 0 || !a.has(e, a.needAffix)
		for _, f := range need {
			ok = ok && a.has(e, f)
		}
		if ok {
			return true
		}
	}
	return false
}

func (a *affixed) accepts(word string, pat int) bool {
	low := strings.ToLower(word)
	if a.iconv != nil {
		low = a.iconv.Replace(low)
	}
	return a.stem(low, pat) || a.suffixed(low, pat, "") || a.prefixed(low, pat) || a.compounded(low)
}

const maxCompoundParts = 6

func parseRule(text string) []ruleStep {
	var steps []ruleStep
	for i := 0; i < len(text); {
		var flag string
		if text[i] == '(' {
			end := strings.IndexByte(text[i:], ')')
			if end < 0 {
				return nil
			}
			flag, i = text[i+1:i+end], i+end+1
		} else {
			_, size := utf8.DecodeRuneInString(text[i:])
			flag, i = text[i:i+size], i+size
		}
		step := ruleStep{flag: flag}
		if i < len(text) && text[i] == '*' {
			step.many, i = true, i+1
		} else if i < len(text) && text[i] == '?' {
			step.maybe, i = true, i+1
		}
		steps = append(steps, step)
	}
	return steps
}

func (c compounding) active() bool {
	return c.flag != "" || c.begin != "" || c.end != "" || len(c.rules) > 0
}

func (a *affixed) compounded(low string) bool {
	if !a.joins.active() {
		return false
	}
	return a.splitInto(low, nil)
}

func (a *affixed) splitInto(rest string, parts []string) bool {
	least := a.joins.min
	if least == 0 {
		least = 3
	}
	if len(parts) == maxCompoundParts {
		return false
	}
	runes := 0
	for i, r := range rest {
		if runes++; runes < least {
			continue
		}
		end := i + utf8.RuneLen(r)
		part := rest[:end]
		if end == len(rest) {
			return len(parts) > 0 && a.joinable(append(parts, part))
		}
		if len(a.words[part]) > 0 && utf8.RuneCountInString(rest[end:]) >= least && a.splitInto(rest[end:], append(parts, part)) {
			return true
		}
	}
	return false
}

func (a *affixed) joinable(parts []string) bool {
	last := len(parts) - 1
	byFlags := true
	for i, part := range parts {
		ok := a.partHas(part, a.joins.flag, i == last)
		ok = ok || i == 0 && a.partHas(part, a.joins.begin, false)
		ok = ok || i > 0 && i < last && a.partHas(part, a.joins.middle, false)
		ok = ok || i == last && a.partHas(part, a.joins.end, true)
		if !ok {
			byFlags = false
			break
		}
	}
	if byFlags {
		return true
	}
	for _, rule := range a.joins.rules {
		if a.followsRule(rule, parts) {
			return true
		}
	}
	return false
}

func (a *affixed) followsRule(rule []ruleStep, parts []string) bool {
	if len(rule) == 0 {
		return len(parts) == 0
	}
	step := rule[0]
	if (step.many || step.maybe) && a.followsRule(rule[1:], parts) {
		return true
	}
	if len(parts) == 0 || !a.partHas(parts[0], step.flag, false) {
		return false
	}
	if step.many {
		return a.followsRule(rule, parts[1:])
	}
	return a.followsRule(rule[1:], parts[1:])
}

func (a *affixed) partHas(part, flag string, last bool) bool {
	if flag == "" {
		return false
	}
	for _, e := range a.words[part] {
		if a.has(e, flag) {
			return true
		}
	}
	if !last {
		return false
	}
	for i := len(part); i >= 1; i-- {
		if i < len(part) && !utf8.RuneStart(part[i]) {
			continue
		}
		for _, r := range a.suffixes[part[i:]] {
			base := part[:i] + r.strip
			if r.cond != nil && !r.cond.MatchString(base) {
				continue
			}
			for _, e := range a.words[base] {
				if a.has(e, r.flag) && a.has(e, flag) {
					return true
				}
			}
		}
	}
	return false
}

func (a *affixed) suffixed(low string, pat int, outer string) bool {
	for i := len(low); i >= 1; i-- {
		if i < len(low) && !utf8.RuneStart(low[i]) {
			continue
		}
		add := low[i:]
		for _, r := range a.suffixes[add] {
			if outer != "" && !slices.Contains(r.next, outer) {
				continue
			}
			base := low[:i] + r.strip
			if r.cond != nil && !r.cond.MatchString(base) {
				continue
			}
			if a.stem(base, pat, r.flag) {
				return true
			}
			if outer == "" && a.suffixed(base, pat, r.flag) {
				return true
			}
			if r.cross && a.crossed(base, pat, r.flag) {
				return true
			}
		}
	}
	return false
}

func (a *affixed) crossed(base string, pat int, suffix string) bool {
	for j := 1; j <= len(base); j++ {
		for _, p := range a.prefixes[base[:j]] {
			if !p.cross {
				continue
			}
			inner := p.strip + base[j:]
			if p.cond != nil && !p.cond.MatchString(inner) {
				continue
			}
			if a.stem(inner, pat, p.flag, suffix) {
				return true
			}
		}
	}
	return false
}

func (a *affixed) prefixed(low string, pat int) bool {
	for j := 1; j <= len(low); j++ {
		if j < len(low) && !utf8.RuneStart(low[j]) {
			continue
		}
		for _, p := range a.prefixes[low[:j]] {
			inner := p.strip + low[j:]
			if p.cond != nil && !p.cond.MatchString(inner) {
				continue
			}
			if a.stem(inner, pat, p.flag) {
				return true
			}
		}
	}
	return false
}

func LoadHunspell(lang Language, aff, dic []byte) error {
	a, stems, err := parseHunspell(aff, dic)
	if err != nil {
		return err
	}
	lists := []*wordList{buildList(strings.Join(stems, "\n"), nil)}
	if lang.English() {
		everyday, _ := cached(listCache, everydayStem+"|", func() (*wordList, error) {
			return buildList(everydayWords, nil), nil
		})
		lists = append(lists, everyday)
	}
	d := &dictionary{lists: lists, prefixes: map[string]struct{}{}, affixed: a}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	h := &handle{lang: lang}
	h.dict.Store(d)
	handles[lang] = h
	return nil
}

func HasDictionary(lang Language) bool {
	if _, ok := registry[lang]; ok {
		return true
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	return handles[lang] != nil
}
