package find

import "strings"

const regexMeta = `\.+*?()|[]{}^$`

func unquoteMeta(text string, cursor int) (string, int) {
	var out strings.Builder
	mapped := -1
	for i := 0; i < len(text); i++ {
		if i == cursor {
			mapped = out.Len()
		}
		if text[i] == '\\' && i+1 < len(text) && strings.IndexByte(regexMeta, text[i+1]) >= 0 {
			i++
			if i == cursor {
				mapped = out.Len()
			}
		}
		out.WriteByte(text[i])
	}
	if mapped < 0 {
		mapped = out.Len()
	}
	return out.String(), mapped
}
