package links

import (
	"strings"

	"mdoffice/internal/core/filename"
)

const linkBreakingChars = "#^[]"

func newNoteNameProblem(name string) string {
	if i := strings.IndexAny(name, linkBreakingChars); i >= 0 {
		return "“" + name[i:i+1] + "” in a name breaks [[links]]"
	}
	return unportableName(name)
}

func unportableName(name string) string { return filename.Unportable(name, "note") }
