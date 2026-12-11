package draw

import (
	"strings"

	"mdoffice/internal/core/buffer"
)

func TruncatePath(s string, maxWidth int, ellipsis string) string {
	if TextWidth(s) <= maxWidth {
		return s
	}
	cut := strings.LastIndexByte(s, '/')
	if cut < 0 {
		return Truncate(s, maxWidth, ellipsis)
	}
	name := s[cut:]
	room := maxWidth - TextWidth(name) - TextWidth(ellipsis)
	if room < 0 {
		return Truncate(s[cut+1:], maxWidth, ellipsis)
	}
	return leading(s[:cut], room) + ellipsis + name
}

func leading(s string, width int) string {
	cut, used := 0, 0
	buffer.EachCluster(s, func(_, end, w int) bool {
		if used+w > width {
			return false
		}
		used += w
		cut = end
		return true
	})
	return s[:cut]
}

func TruncateName(s string, maxWidth int, ellipsis string) string {
	if TextWidth(s) <= maxWidth {
		return s
	}
	room := maxWidth - TextWidth(ellipsis)
	if room <= 0 {
		return ""
	}
	ext := ""
	if dot := strings.LastIndexByte(s, '.'); dot > 0 && TextWidth(s[dot:])*2 <= room {
		ext = s[dot:]
	}
	stem := strings.TrimSuffix(s, ext)
	room -= TextWidth(ext)
	tail := room / 3
	return leading(stem, room-tail) + ellipsis + trailing(stem, tail) + ext
}

func trailing(s string, width int) string {
	var ends []int
	var widths []int
	buffer.EachCluster(s, func(_, end, w int) bool {
		ends = append(ends, end)
		widths = append(widths, w)
		return true
	})
	start, used := len(s), 0
	for i := len(ends) - 1; i >= 0; i-- {
		if used+widths[i] > width {
			break
		}
		used += widths[i]
		if i == 0 {
			start = 0
		} else {
			start = ends[i-1]
		}
	}
	return s[start:]
}
