package voice

import (
	"bytes"
	"compress/zlib"
	"strings"
	"unicode"
)

var knownHallucinations = map[string]bool{
	"the":                             true,
	"you":                             true,
	"youre":                           true,
	"bye":                             true,
	"haha":                            true,
	"blankaudio":                      true,
	"theend":                          true,
	"thankyouforwatching":             true,
	"thanksforwatching":               true,
	"thenextvideoisonthenextvideo":    true,
	"pleasesubscribe":                 true,
	"subtitlesbytheamaraorgcommunity": true,
}

const (
	compressionRatioThreshold = 2.4
	loopMinWords              = 8
	loopUniqueRatio           = 0.4
	repeatSimilarity          = 0.7
)

func DropHallucinations(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	segments := splitSegments(text)
	kept := make([]string, 0, len(segments))
	var previous []string
	for _, seg := range segments {
		words := wordsOf(seg)
		if isHallucination(seg) || isLooping(seg) || wordSimilarity(words, previous) >= repeatSimilarity {
			continue
		}
		kept = append(kept, seg)
		previous = words
	}
	return strings.TrimSpace(strings.Join(kept, " "))
}

func splitSegments(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

func isHallucination(text string) bool {
	key := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text)
	return key == "" || knownHallucinations[key]
}

func wordsOf(text string) []string {
	return strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, text))
}

func wordSimilarity(a, b []string) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inB := make(map[string]bool, len(b))
	for _, w := range b {
		inB[w] = true
	}
	shared := 0
	for _, w := range a {
		if inB[w] {
			shared++
		}
	}
	return float64(shared) / float64(max(len(a), len(b)))
}

func isLooping(text string) bool {
	return compressionRatio(text) > compressionRatioThreshold || repeatsWords(text)
}

func repeatsWords(text string) bool {
	words := wordsOf(text)
	if len(words) < loopMinWords {
		return false
	}
	unique := make(map[string]bool, len(words))
	for _, w := range words {
		unique[w] = true
	}
	return float64(len(unique))/float64(len(words)) < loopUniqueRatio
}

func compressionRatio(text string) float64 {
	if len(text) < 32 {
		return 0
	}
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	_, _ = w.Write([]byte(text))
	_ = w.Close()
	if buf.Len() == 0 {
		return 0
	}
	return float64(len(text)) / float64(buf.Len())
}
