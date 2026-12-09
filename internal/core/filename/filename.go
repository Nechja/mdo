package filename

import (
	"strings"
	"unicode"
)

const unportableChars = `<>:"\|?*`

var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func Unportable(name, kind string) string {
	if i := strings.IndexAny(name, unportableChars); i >= 0 {
		return "“" + name[i:i+1] + "” is not allowed in " + kind + " names"
	}
	if strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return "control characters are not allowed"
	}
	for _, part := range strings.Split(name, "/") {
		stem := strings.ToUpper(strings.TrimSuffix(part, ".md"))
		if dot := strings.IndexByte(stem, '.'); dot >= 0 {
			stem = stem[:dot]
		}
		switch {
		case reservedNames[strings.TrimSpace(stem)]:
			return "“" + part + "” is reserved on Windows"
		case part != "" && part != "." && part != ".." && strings.TrimRight(part, ". ") != part:
			return "names cannot end with . or a space"
		}
	}
	return ""
}
