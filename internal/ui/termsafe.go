package ui

import (
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
)

func terminalSafe(s string) string {
	var b strings.Builder
	buffer.EachCluster(s, func(start, end, _ int) bool {
		cluster := s[start:end]
		if buffer.Renderable(cluster) && !strings.ContainsFunc(cluster, unsafeRune) {
			b.WriteString(cluster)
		}
		return true
	})
	return b.String()
}

func unsafeRune(r rune) bool {
	switch {
	case unicode.IsControl(r), r == '؜', r == '‎', r == '‏':
		return true
	case r >= '‪' && r <= '‮', r >= '⁦' && r <= '⁩':
		return true
	}
	return r == unicode.ReplacementChar
}
