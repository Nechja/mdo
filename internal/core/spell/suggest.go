package spell

import (
	"math"
	"math/bits"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func (c *Checker) Suggest(word string, n int) []string {
	same := clean(word)
	var out []string
	for _, s := range c.suggest(word, n) {
		if clean(s) != same {
			out = append(out, s)
		}
	}
	return out
}

func (c *Checker) suggest(word string, n int) []string {
	d := c.handle.Load().get()
	if n <= 0 || d.err != nil {
		return nil
	}
	word = clean(word)
	if c.check(d, word, Options{}) {
		return nil
	}
	low := strings.ToLower(word)
	if valid, isOrdinal := ordinal([]byte(low)); isOrdinal && !valid {
		digits := word[:len(word)-2]
		suffix := ordinalSuffix([]byte(digits))
		if patternOf(word) == patUpper {
			suffix = strings.ToUpper(suffix)
		}
		return []string{digits + suffix}
	}
	if strings.HasSuffix(low, "'s") {
		stem, tail := word[:len(word)-2], word[len(word)-2:]
		return mapAll(c.suggest(stem, n), func(s string) string { return s + tail })
	}
	if strings.Contains(word, "-") {

		parts := strings.Split(word, "-")
		for i, p := range parts {
			if p == "" || c.check(d, p, Options{}) {
				continue
			}
			if _, ok := d.prefixes[strings.ToLower(p)]; ok && i < len(parts)-1 {
				continue
			}
			return mapAll(c.suggestWord(d, p, n), func(s string) string {
				fixed := append([]string(nil), parts...)
				fixed[i] = s
				return strings.Join(fixed, "-")
			})
		}
		return nil
	}
	return c.suggestWord(d, word, n)
}

func mapAll(in []string, fn func(string) string) []string {
	for i, s := range in {
		in[i] = fn(s)
	}
	return in
}

type candidate struct {
	text  string
	score int
}

const (
	tier           = 1000
	frequencyScale = 7
	unrankedCost   = 105
	userWordRank   = 1500
	firstLetter    = 40
	transposition  = -40
	doubledLetter  = -20
	vowelSwap      = -15
	adjacentKey    = -10
	unrelatedSubst = 25

	missingApostrophe = -105
	possessiveBonus   = -10

	displacedLetter = 30
	extraLetter     = 35

	commonRank    = 1000
	commonSplit   = -25
	uncommonSplit = 20

	shortPartRank = 150

	soundAlikeNear = -30
	soundAlikeFar  = -10

	soundAlikeFarMin = 6
)

var soundAlikes = [][2]string{
	{"ite", "ight"}, {"ight", "ite"},
	{"ou", "o"}, {"au", "o"},
	{"ar", "er"}, {"er", "ar"}, {"or", "er"}, {"er", "or"},
	{"ent", "eant"}, {"ant", "ent"}, {"ent", "ant"},
	{"ance", "ence"}, {"ence", "ance"}, {"able", "ible"}, {"ible", "able"},
	{"f", "ph"}, {"ph", "f"}, {"shun", "tion"}, {"sion", "tion"}, {"tion", "sion"},
	{"ea", "ee"}, {"ee", "ea"},
}

func soundAlikeWords(d *dictionary, low string) map[string]struct{} {
	out := map[string]struct{}{}
	frontier := []string{low}
	for range 2 {
		var next []string
		for _, w := range frontier {
			next = expandSoundAlikes(d, low, w, out, next)
		}
		frontier = next
	}
	return out
}

func expandSoundAlikes(d *dictionary, low, w string, out map[string]struct{}, next []string) []string {
	for _, sa := range soundAlikes {
		for i := 0; ; i++ {
			j := strings.Index(w[i:], sa[0])
			if j < 0 {
				break
			}
			i += j
			v := w[:i] + sa[1] + w[i+len(sa[0]):]
			if _, seen := out[v]; seen || v == low {
				continue
			}
			if _, ok := d.lowerRank(v); ok {
				out[v] = struct{}{}
			}
			next = append(next, v)
		}
	}
	return next
}

func (c *Checker) suggestWord(d *dictionary, word string, n int) []string {
	low := strings.ToLower(word)
	in := []rune(low)
	if len(in) < 2 {
		return nil
	}

	maxDist := 2
	if len(in) <= 3 {
		maxDist = 1
	}
	inMask := letterMask(low)
	alikes := soundAlikeWords(d, low)
	var sc scratch
	var cands []candidate
	consider := func(orig, candLow string, rank int) {
		b := sc.runes(candLow)
		dist := sc.distance(in, b, maxDist)
		if dist > maxDist {
			return
		}
		edits := dist
		if dist == 2 && sameLetters(in, b) {
			edits = 1
		}
		cost := editCost(in, b, dist)
		if _, ok := alikes[candLow]; ok && dist == 1 {
			cost = min(cost, soundAlikeNear)
		}
		cands = append(cands, candidate{orig, edits*tier + frequencyCost(rank) + cost})
	}
	for w := range alikes {
		if sc.distance(in, sc.runes(w), 1) > 1 {
			rank, _ := d.lowerRank(w)
			score := frequencyCost(rank) + soundAlikeFar
			if len(in) < soundAlikeFarMin {
				score = tier + frequencyCost(rank) + soundAlikeNear
			}
			cands = append(cands, candidate{w, score})
		}
	}
	for _, l := range d.lists {
		for i, m := range l.mask {
			if bits.OnesCount32(m^inMask) > 2*maxDist {
				continue
			}
			if dn := int(l.nrunes[i]) - len(in); dn > maxDist || dn < -maxDist {
				continue
			}
			consider(l.orig[i], l.low[i], int(l.rank[i]))
		}
	}
	c.mu.RLock()
	for candLow, entries := range c.user {
		for _, e := range entries {
			consider(e, candLow, userWordRank)
		}
	}
	c.mu.RUnlock()
	cands = append(cands, splits(d, in)...)

	if stem, ok := strings.CutSuffix(low, "s"); ok && len(in) > 2 && c.check(d, word[:len(word)-1], Options{}) {
		rank, _ := d.lowerRank(stem)
		cands = append(cands, candidate{word[:len(word)-1] + "'" + word[len(word)-1:], tier + frequencyCost(rank) + possessiveBonus})
	}

	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score < cands[j].score
		}
		return cands[i].text < cands[j].text
	})
	pat := patternOf(word)
	out := make([]string, 0, min(n, len(cands)))
	seen := make(map[string]struct{}, n)
	for _, cd := range cands {
		if len(out) == n {
			break
		}
		s := applyCase(cd.text, pat)
		if _, dup := seen[s]; dup || s == word {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}

func frequencyCost(rank int) int {
	if rank >= noRank {
		return unrankedCost
	}
	return int(frequencyScale * math.Log2(float64(rank)+2))
}

func editCost(a, b []rune, dist int) int {
	cost := 0
	if a[0] != b[0] {

		cost += firstLetter
	}
	if dist == 2 && sameLetters(a, b) {
		cost += displacedLetter
	}
	if dist != 1 {
		return cost
	}
	p := 0
	for p < len(a) && p < len(b) && a[p] == b[p] {
		p++
	}
	s := 0
	for s < len(a)-p && s < len(b)-p && a[len(a)-1-s] == b[len(b)-1-s] {
		s++
	}
	ra, rb := a[p:len(a)-s], b[p:len(b)-s]
	switch {
	case len(ra) == 2 && len(rb) == 2:
		cost += transposition
	case len(ra) == 1 && len(rb) == 1:
		switch {
		case isVowel(ra[0]) && isVowel(rb[0]):
			cost += vowelSwap
		case adjacentKeys(ra[0], rb[0]):
			cost += adjacentKey
		default:
			cost += unrelatedSubst
		}
	case len(rb) == 1:
		if rb[0] == '\'' {
			cost += missingApostrophe
		} else if doubled(b, p) {
			cost += doubledLetter
		}
	case len(ra) == 1:
		if doubled(a, p) {
			cost += doubledLetter
		} else {
			cost += extraLetter
		}
	}
	return cost
}

func sameLetters(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	var counts [128]int8
	for i := range a {
		if a[i] >= 128 || b[i] >= 128 {
			return false
		}
		counts[a[i]]++
		counts[b[i]]--
	}
	return counts == [128]int8{}
}

func doubled(w []rune, i int) bool {
	return i > 0 && w[i-1] == w[i] || i+1 < len(w) && w[i+1] == w[i]
}

func isVowel(r rune) bool { return strings.ContainsRune("aeiouy", r) }

var keyNeighbours = buildKeyNeighbours()

func buildKeyNeighbours() (t [26]uint32) {
	rows := []struct {
		keys   string
		offset float64
	}{{"qwertyuiop", 0}, {"asdfghjkl", 0.25}, {"zxcvbnm", 0.75}}
	for ri, r := range rows {
		for ki, k := range r.keys {
			for rj, r2 := range rows {
				for kj, k2 := range r2.keys {
					dx := math.Abs(float64(ki) + r.offset - float64(kj) - r2.offset)
					if k != k2 && ri-rj <= 1 && rj-ri <= 1 && dx <= 1 {
						t[k-'a'] |= 1 << (k2 - 'a')
					}
				}
			}
		}
	}
	return t
}

func adjacentKeys(a, b rune) bool {
	if a < 'a' || a > 'z' || b < 'a' || b > 'z' {
		return false
	}
	return keyNeighbours[a-'a']&(1<<(b-'a')) != 0
}

func splits(d *dictionary, in []rune) []candidate {
	var out []candidate
	for i := 1; i < len(in); i++ {
		left, right := string(in[:i]), string(in[i:])
		lr, ok := splitPart(d, left)
		if !ok {
			continue
		}
		rr, ok := splitPart(d, right)
		if !ok {
			continue
		}
		worst := max(lr, rr)
		if left == "i" {
			left = "I"
		}
		score := tier + frequencyCost(worst)
		switch {
		case worst < commonRank:
			score += commonSplit
		case worst < noRank:
			score += uncommonSplit
		case min(lr, rr) < noRank:
			score += tier
		default:
			continue
		}
		out = append(out, candidate{left + " " + right, score})
	}
	return out
}

func splitPart(d *dictionary, part string) (rank int, ok bool) {
	n := utf8.RuneCountInString(part)
	if n == 1 {

		return 0, part == "a" || part == "i"
	}
	rank, ok = d.lowerRank(part)
	if n == 2 && rank >= shortPartRank {
		return 0, false
	}
	return rank, ok
}

func applyCase(s string, pat int) string {
	switch pat {
	case patUpper:
		return strings.ToUpper(s)
	case patTitle:
		r, size := utf8.DecodeRuneInString(s)
		if unicode.IsLower(r) {
			return string(unicode.ToUpper(r)) + s[size:]
		}
	}
	return s
}

type scratch struct {
	b                []rune
	prev2, prev, cur []int
}

func (s *scratch) runes(w string) []rune {
	s.b = s.b[:0]
	for _, r := range w {
		s.b = append(s.b, r)
	}
	return s.b
}

func (s *scratch) distance(a, b []rune, limit int) int {
	if n := len(b) + 1; cap(s.cur) < n {
		s.prev2, s.prev, s.cur = make([]int, n*2), make([]int, n*2), make([]int, n*2)
	}
	prev2, prev, cur := s.prev2[:len(b)+1], s.prev[:len(b)+1], s.cur[:len(b)+1]
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		best := i
		for j := 1; j <= len(b); j++ {
			v := prev[j-1]
			if a[i-1] != b[j-1] {
				v = min(v, prev[j], cur[j-1]) + 1
				if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
					v = min(v, prev2[j-2]+1)
				}
			}
			cur[j] = v
			best = min(best, v)
		}

		if best > limit+1 {
			return best
		}
		prev2, prev, cur = prev, cur, prev2
	}
	return prev[len(b)]
}
