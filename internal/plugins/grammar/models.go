package grammar

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"mdoffice/internal/ports"
)

var everydayFamilies = []string{"gemma", "llama3", "qwen", "mistral", "phi", "granite", "llama"}

var slowOrSpecialised = []string{"deepseek-r1", "gpt-oss", "qwq", "-r1", "think", "magistral", "coder", "code", "vision", "-vl", "llava", "guard", "embed", "rerank", "whisper", "tts"}

var parameterCount = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])e?(\d+(?:\.\d+)?)([bm])(?:$|[^a-z0-9])`)

func sameModel(a, b string) bool {
	trim := func(s string) string { return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(s)), ":latest") }
	return a != "" && trim(a) == trim(b)
}

func billions(m ports.GrammarModel) (float64, bool) {
	for _, text := range []string{m.Size, m.ID} {
		if match := parameterCount.FindStringSubmatch(text); match != nil {
			n, err := strconv.ParseFloat(match[1], 64)
			if err != nil || n <= 0 {
				continue
			}
			if strings.EqualFold(match[2], "m") {
				n /= 1000
			}
			return n, true
		}
	}
	return 0, false
}

func modelRank(m ports.GrammarModel) (tier int, distance float64) {
	name := strings.ToLower(m.ID)
	tier = len(everydayFamilies)
	for i, family := range everydayFamilies {
		if strings.HasPrefix(name, family) || strings.Contains(name, "/"+family) {
			tier = i
			break
		}
	}
	for _, marker := range slowOrSpecialised {
		if strings.Contains(name, marker) {
			tier = len(everydayFamilies) + 1
			break
		}
	}
	distance = 1
	if size, ok := billions(m); ok {
		distance = math.Abs(math.Log(size / 6))
		if size < 2 {
			distance += 2
		}
	}
	return tier, distance
}

func preferredModel(models []ports.GrammarModel, configured string) int {
	for i, m := range models {
		if sameModel(m.ID, configured) {
			return i
		}
	}
	best := -1
	bestTier, bestDistance := 0, 0.0
	for i, m := range models {
		tier, distance := modelRank(m)
		if best < 0 || tier < bestTier || tier == bestTier && distance < bestDistance {
			best, bestTier, bestDistance = i, tier, distance
		}
	}
	return best
}
