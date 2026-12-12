package rules

import (
	"context"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/adapters/llm/internal/mdmask"
	"mdoffice/internal/ports"
)

type Checker struct{}

var _ ports.GrammarChecker = (*Checker)(nil)

func New() *Checker { return &Checker{} }

func (*Checker) Name() string { return "basic" }

func (*Checker) Check(ctx context.Context, text string) ([]ports.GrammarIssue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := &doc{text: text, m: mdmask.Mask(text)}
	d.tokenize()
	d.doubledWords()
	d.articles()
	d.sentenceCapitals()
	d.spacing()
	d.repeatedPunctuation()

	sort.SliceStable(d.issues, func(i, j int) bool { return d.issues[i].Start < d.issues[j].Start })
	out := d.issues[:0]
	end := 0
	for _, is := range d.issues {
		if is.Start < end {
			continue
		}
		out = append(out, is)
		end = is.End
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

type word struct{ start, end int }

type doc struct {
	text   string
	m      []bool
	words  []word
	issues []ports.GrammarIssue
}

func (d *doc) add(start, end int, msg, repl string) {
	d.issues = append(d.issues, ports.GrammarIssue{Start: start, End: end, Message: msg, Replacement: repl})
}

func isApostrophe(r rune) bool { return r == '\'' || r == '’' }

func (d *doc) tokenize() {
	for i := 0; i < len(d.text); {
		r, n := utf8.DecodeRuneInString(d.text[i:])
		if d.m[i] || !unicode.IsLetter(r) {
			i += n
			continue
		}
		end := d.wordEnd(i + n)
		d.words = append(d.words, word{i, end})
		i = end
	}
}

func (d *doc) wordEnd(j int) int {
	for j < len(d.text) && !d.m[j] {
		r, n := utf8.DecodeRuneInString(d.text[j:])
		if unicode.IsLetter(r) || unicode.IsMark(r) {
			j += n
			continue
		}
		if isApostrophe(r) && d.unmaskedLetterAt(j+n) {
			j += n
			continue
		}
		break
	}
	return j
}

func (d *doc) unmaskedLetterAt(i int) bool {
	if i >= len(d.text) || d.m[i] {
		return false
	}
	r, _ := utf8.DecodeRuneInString(d.text[i:])
	return unicode.IsLetter(r)
}

func (d *doc) before(i int) rune {
	if i <= 0 {
		return 0
	}
	r, _ := utf8.DecodeLastRuneInString(d.text[:i])
	return r
}

func (d *doc) after(i int) rune {
	if i >= len(d.text) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(d.text[i:])
	return r
}

func (d *doc) gap(a, b int) bool {
	if b <= a {
		return false
	}
	newlines := 0
	for i := a; i < b; i++ {
		if d.m[i] {
			return false
		}
		switch d.text[i] {
		case ' ', '\t', '\r':
		case '\n':
			newlines++
		default:
			return false
		}
	}
	return newlines <= 1
}

var allowedDoubles = set("had", "that", "ha", "bye", "blah", "no", "knock", "now", "there",
	"very", "tut", "la", "yada", "cha", "so", "hear", "well", "boo", "yo", "tsk", "night", "oh")

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func (d *doc) doubledWords() {
	for i := 0; i+1 < len(d.words); i++ {
		a, b := d.words[i], d.words[i+1]
		if !d.gap(a.end, b.start) {
			continue
		}
		wa, wb := d.text[a.start:a.end], d.text[b.start:b.end]
		if !strings.EqualFold(wa, wb) {
			continue
		}

		if r, _ := utf8.DecodeRuneInString(wb); !unicode.IsLower(r) {
			continue
		}
		lower := strings.ToLower(wa)
		if allowedDoubles[lower] {
			continue
		}

		if utf8.RuneCountInString(wa) == 1 && lower != "a" && lower != "i" {
			continue
		}
		if glued(d.before(a.start)) || glued(d.after(b.end)) {
			continue
		}
		d.add(a.start, b.end, "Repeated word “"+wb+"”", wa)
	}
}

func glued(r rune) bool {
	return unicode.IsDigit(r) || strings.ContainsRune("-'’./@\\_", r)
}

type sound int

const (
	unknown sound = iota
	vowel
	consonant
)

var notNouns = set("is", "in", "of", "or", "and", "as", "at", "it", "if", "on", "are", "an", "a",
	"was", "were", "the", "to", "i")

func (d *doc) articles() {
	for _, w := range d.words {
		s := d.text[w.start:w.end]
		if s != "a" && s != "A" && s != "an" && s != "An" {
			continue
		}
		if p := d.before(w.start); p != 0 && !unicode.IsSpace(p) && !strings.ContainsRune("(\"“‘'*_", p) {
			continue
		}

		if s[0] == 'A' && !d.sentenceStart(w.start) {
			continue
		}
		k := w.end
		for k < len(d.text) && (d.text[k] == ' ' || d.text[k] == '\t' || d.text[k] == '\n' || d.text[k] == '\r') {
			k++
		}
		if !d.gap(w.end, k) || k >= len(d.text) || d.m[k] {
			continue
		}
		snd := d.soundAt(k)
		isAn := len(s) == 2
		switch {
		case snd == vowel && !isAn:
			d.add(w.start, w.end, "Use “an” before a vowel sound", s+"n")
		case snd == consonant && isAn:
			d.add(w.start, w.end, "Use “a” before a consonant sound", s[:1])
		}
	}
}

func (d *doc) sentenceStart(i int) bool {
	for i > 0 {
		if d.m[i-1] {
			return true
		}
		r, n := utf8.DecodeLastRuneInString(d.text[:i])
		switch {
		case r == '\n':
			return true
		case r == ' ' || r == '\t' || r == '\r' || strings.ContainsRune("*_\"“‘'(", r):
			i -= n
		default:
			return strings.ContainsRune(".!?:", r)
		}
	}
	return true
}

var spelledOut = set("MRI", "FBI", "API", "URL", "UI", "UX", "IDE", "IP", "ID", "OS", "AI", "IO",
	"EU", "UK", "US", "USA", "USB", "UFO", "CEO", "CIA", "ATM", "SUV", "NBA", "NFL", "MBA", "MIT",
	"NGO", "MVP", "SOS", "SSO", "IOU", "HIV", "LED", "IT", "PDA", "CPU", "GPU", "EKG", "ECG",
	"IRS", "NSA", "UN", "IQ", "EP", "ER", "OEM", "ISP", "IRC", "IM", "AC", "AA", "AWS", "SDK",
	"SEO", "ETA", "IPO", "OCR", "ORM", "UDP", "UTF", "UUID", "URI", "IOT", "ACL", "AST")

func letterSound(c byte) sound {
	if strings.IndexByte("AEFHILMNORSX", c) >= 0 {
		return vowel
	}
	return consonant
}

func (d *doc) soundAt(k int) sound {
	t := d.text
	end := k
	for end < len(t) && !d.m[end] && isASCIIAlnum(t[end]) {
		end++
	}
	if end == k {
		return unknown
	}
	tok := t[k:end]
	if tok[0] >= '0' && tok[0] <= '9' {
		digits := tok
		for i := 0; i < len(tok); i++ {
			if tok[i] < '0' || tok[i] > '9' {
				digits = tok[:i]
				break
			}
		}

		grouped := end+1 < len(t) && (t[end] == ',' || t[end] == '.') && t[end+1] >= '0' && t[end+1] <= '9'
		switch {
		case digits[0] == '8':
			return vowel
		case digits[0] != '1':
			return consonant
		case grouped || len(digits) > 2:
			return unknown
		case digits == "11" || digits == "18":
			return vowel
		}
		return consonant
	}
	letters := tok
	for i := 0; i < len(tok); i++ {
		if tok[i] >= '0' && tok[i] <= '9' {
			letters = tok[:i]
			break
		}
	}

	if r := d.after(end); r >= utf8.RuneSelf && unicode.IsLetter(r) {
		return unknown
	}
	if len(letters) == len(tok) && notNouns[strings.ToLower(tok)] {
		return unknown
	}
	if len(letters) == 1 {
		if letters[0] >= 'A' && letters[0] <= 'Z' && (end-k > 1 || d.after(end) == '-') {
			return letterSound(letters[0])
		}
		return unknown
	}
	acronym := strings.TrimSuffix(letters, "s")
	if len(acronym) >= 2 && acronym == strings.ToUpper(acronym) {
		if acronym != "SQL" && (!strings.ContainsAny(acronym, "AEIOU") || spelledOut[acronym]) {
			return letterSound(acronym[0])
		}
		return unknown
	}

	if letters[1] >= 'A' && letters[1] <= 'Z' && letters[0] >= 'A' && letters[0] <= 'Z' {
		return unknown
	}
	return wordSound(strings.ToLower(letters))
}

func isASCIIAlnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func hasPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func isVowel(c byte) bool { return strings.IndexByte("aeiou", c) >= 0 }

func wordSound(w string) sound {
	if !strings.ContainsAny(w, "aeiouy") {
		return unknown
	}
	switch {
	case hasPrefix(w, "hour", "honest", "honor", "honour", "heir"):
		return vowel
	case hasPrefix(w, "herb", "histor", "homage", "hotel"):
		return unknown
	case w == "one" || w == "ones" || w == "once" || w == "oneself" || w == "onetime":
		return consonant
	case hasPrefix(w, "eu", "ew"):
		return consonant
	case w[0] == 'u':
		switch {
		case hasPrefix(w, "uniss"), hasPrefix(w, "uk"):
			return unknown
		case hasPrefix(w, "uni"):

			if len(w) > 3 && strings.IndexByte("nmdr", w[3]) >= 0 {
				return unknown
			}
			return consonant
		case hasPrefix(w, "use", "usa", "usi", "usu", "uti", "ute", "uto", "ura", "ure", "uri",
			"uro", "uru", "ubi", "uga", "ufo", "unanim"):
			return consonant
		case len(w) > 1 && !isVowel(w[1]):
			return vowel
		}
		return unknown
	case w[0] == 'y':
		if len(w) > 1 && isVowel(w[1]) {
			return consonant
		}
		return unknown
	case isVowel(w[0]):
		return vowel
	}
	return consonant
}

var abbreviations = set("etc", "vs", "cf", "al", "approx", "fig", "figs", "eq", "no", "nos",
	"vol", "pp", "ed", "eds", "dr", "mr", "mrs", "ms", "prof", "sr", "jr", "st", "mt", "inc",
	"ltd", "co", "corp", "dept", "est", "min", "max", "sec", "hr", "hrs", "ca", "viz", "resp",
	"ref", "refs", "ch", "para", "incl", "excl", "misc", "tel", "ext", "gen", "col", "sgt",
	"capt", "lt", "rev", "hon", "jan", "feb", "mar", "apr", "jun", "jul", "aug", "sep", "sept",
	"oct", "nov", "dec", "mon", "tue", "tues", "wed", "thu", "thur", "thurs", "fri", "sat", "sun",
	"ave", "blvd", "rd", "op", "ibid", "esp", "ie", "eg", "aka", "wrt", "gov", "sen", "rep",
	"messrs", "mme", "mlle", "ex", "abbr", "art", "div", "seq", "var", "ver", "orig", "trans")

var lowercaseNames = set("npm", "npx", "pnpm", "git", "curl", "wget", "pip", "sudo", "grep", "sed", "awk",
	"rsync", "chmod", "chown", "mkdir", "rmdir", "kubectl", "docker", "systemd", "systemctl", "nginx", "redis",
	"sqlite", "ffmpeg", "tmux", "vim", "nvim", "emacs", "bash", "zsh", "gofmt", "rustc", "rustup", "cmake",
	"localhost", "stdin", "stdout", "stderr", "apt", "dnf", "pacman", "xargs", "jq", "numpy", "pandas", "pytest",
	"eslint", "webpack", "vite", "deno", "gcc", "clang", "mdo", "iptables", "cron", "crontab", "ssh", "scp")

func (d *doc) sentenceCapitals() {
	t := d.text
	for i := 0; i+1 < len(d.words); i++ {
		a, b := d.words[i], d.words[i+1]
		if a.end >= len(t) || d.m[a.end] || strings.IndexByte(".!?", t[a.end]) < 0 {
			continue
		}
		if !d.gap(a.end+1, b.start) {
			continue
		}
		wa, wb := t[a.start:a.end], t[b.start:b.end]

		if utf8.RuneCountInString(wa) < 2 {
			continue
		}
		if t[a.end] == '.' && abbreviations[strings.ToLower(wa)] {
			continue
		}
		if strings.ContainsRune("./@\\_", d.before(a.start)) {
			continue
		}
		first, n := utf8.DecodeRuneInString(wb)
		if !unicode.IsLower(first) {
			continue
		}

		if strings.IndexFunc(wb, unicode.IsUpper) >= 0 {
			continue
		}
		if utf8.RuneCountInString(wb) == 1 && wb != "a" && wb != "i" {
			continue
		}
		if lowercaseNames[wb] || !strings.ContainsAny(wb, "aeiouy") {
			continue
		}

		next := d.after(b.end)
		if unicode.IsDigit(next) || strings.ContainsRune("_(/\\@=:", next) {
			continue
		}
		if next == '.' {
			if r := d.after(b.end + 1); unicode.IsLetter(r) || unicode.IsDigit(r) {
				continue
			}
		}
		d.add(b.start, b.end, "Capitalize the first word of a sentence",
			string(unicode.ToUpper(first))+wb[n:])
	}
}

func (d *doc) spacing() {
	t := d.text
	for i := 0; i < len(t); i++ {
		if d.m[i] {
			continue
		}
		switch c := t[i]; c {
		case ',', '.':
			j := i
			for j > 0 && (t[j-1] == ' ' || t[j-1] == '\t') && !d.m[j-1] {
				j--
			}
			if j == i || j == 0 || d.m[j-1] {
				continue
			}
			if p := d.before(j); !unicode.IsLetter(p) && !unicode.IsDigit(p) && !strings.ContainsRune(")\"”", p) {
				continue
			}
			next := d.after(i + 1)
			if c == '.' {

				if next != 0 && !unicode.IsSpace(next) && !strings.ContainsRune(")\"”’'*_", next) {
					continue
				}
				d.add(j, i+1, "Remove the space before the period", ".")
			} else {
				if next == ',' {
					continue
				}
				d.add(j, i+1, "Remove the space before the comma", ",")
			}
		case ' ':
			j := i
			for j < len(t) && t[j] == ' ' && !d.m[j] {
				j++
			}

			if j-i >= 2 && i > 0 && !d.m[i-1] && j < len(t) && !d.m[j] {
				p, n := d.before(i), d.after(j)
				opens := unicode.IsLetter(n) || unicode.IsDigit(n) || strings.ContainsRune("(\"“‘'", n)
				switch {
				case !opens:
				case unicode.IsLetter(p) || unicode.IsDigit(p) || strings.ContainsRune(",;)\"”’'", p):
					d.add(i, j, "Multiple spaces between words", " ")
				case j-i >= 3 && strings.ContainsRune(".!?:", p):
					d.add(i, j, "Too many spaces after the sentence", " ")
				}
			}
			i = j - 1
		}
	}
}

func (d *doc) repeatedPunctuation() {
	t := d.text
	for i := 0; i+1 < len(t); i++ {
		c := t[i]
		if (c != ',' && c != ';' && c != '.') || d.m[i] || t[i+1] != c {
			continue
		}
		j := i
		for j < len(t) && t[j] == c && !d.m[j] {
			j++
		}
		start := i
		i = j - 1

		if c == '.' && j-start != 2 {
			continue
		}
		p := d.before(start)
		if !unicode.IsLetter(p) && !(c != '.' && (unicode.IsDigit(p) || strings.ContainsRune(")\"”", p))) {
			continue
		}
		if n := d.after(j); n != 0 && !unicode.IsSpace(n) {
			continue
		}
		d.add(start, j, "Repeated punctuation", string(c))
	}
}
