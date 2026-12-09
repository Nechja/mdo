package gitstate

import (
	"bytes"
	"strconv"
	"strings"
)

type ChangedFile struct {
	Status     byte
	Path       string
	Orig       string
	Similarity int
	Added      int
	Deleted    int
	Binary     bool
}

func (f ChangedFile) Identical() bool { return f.Status == 'R' && f.Similarity == 100 }

func ApplyNumstat(files []ChangedFile, data []byte) {
	at := map[string]int{}
	for i, f := range files {
		at[f.Path] = i
	}
	fields := bytes.Split(bytes.TrimRight(data, "\x00"), []byte{0})
	for i := 0; i < len(fields); i++ {
		parts := strings.SplitN(string(fields[i]), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		name := parts[2]
		if name == "" && i+2 < len(fields) {
			name = string(fields[i+2])
			i += 2
		}
		k, ok := at[name]
		if !ok {
			continue
		}
		if parts[0] == "-" {
			files[k].Binary = true
			continue
		}
		files[k].Added, _ = strconv.Atoi(parts[0])
		files[k].Deleted, _ = strconv.Atoi(parts[1])
	}
}

func (f ChangedFile) Label() string {
	if f.Orig != "" {
		return f.Orig + " → " + f.Path
	}
	return f.Path
}

func ParseNameStatus(data []byte) []ChangedFile {
	fields := bytes.Split(bytes.TrimRight(data, "\x00"), []byte{0})
	var out []ChangedFile
	for i := 0; i < len(fields); i++ {
		code := string(fields[i])
		if code == "" {
			continue
		}
		f := ChangedFile{Status: code[0]}
		f.Similarity, _ = strconv.Atoi(code[1:])
		switch f.Status {
		case 'R', 'C':
			if i+2 >= len(fields) {
				return out
			}
			f.Orig, f.Path = string(fields[i+1]), string(fields[i+2])
			i += 2
		default:
			if i+1 >= len(fields) {
				return out
			}
			f.Path = string(fields[i+1])
			i++
		}
		if f.Status == 'C' {
			f.Status, f.Orig = 'A', ""
		}
		out = append(out, f)
	}
	return out
}

type PatchHunk struct {
	Line               int
	OldStart, OldCount int
	NewStart, NewCount int
	Context            string
}

type PatchFile struct {
	Old, New string
	Status   byte
	Line     int
	Hunks    []PatchHunk
}

func (f PatchFile) Path() string {
	if f.New != "" {
		return f.New
	}
	return f.Old
}

func ParseHunkHeader(line string) (PatchHunk, bool) {
	if !strings.HasPrefix(line, "@@ -") {
		return PatchHunk{}, false
	}
	rest := line[4:]
	end := strings.Index(rest, " @@")
	if end < 0 {
		return PatchHunk{}, false
	}
	ranges := strings.Fields(rest[:end])
	if len(ranges) != 2 || !strings.HasPrefix(ranges[1], "+") {
		return PatchHunk{}, false
	}
	var h PatchHunk
	var ok1, ok2 bool
	h.OldStart, h.OldCount, ok1 = hunkRange(ranges[0])
	h.NewStart, h.NewCount, ok2 = hunkRange(ranges[1][1:])
	h.Context = strings.TrimSpace(rest[end+3:])
	return h, ok1 && ok2
}

func hunkRange(s string) (start, count int, ok bool) {
	a, b, has := strings.Cut(s, ",")
	start, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if has {
		if count, err = strconv.Atoi(b); err != nil {
			return 0, 0, false
		}
	}
	return start, count, true
}

func stripSide(path, prefix string) string {
	path = strings.TrimSpace(path)
	if tab := strings.IndexByte(path, '\t'); tab >= 0 {
		path = path[:tab]
	}
	if path == "/dev/null" {
		return ""
	}
	return strings.TrimPrefix(path, prefix)
}

func ParsePatch(lines []string) []PatchFile {
	var out []PatchFile
	var cur *PatchFile
	oldLeft, newLeft := 0, 0
	start := func(at int) {
		out = append(out, PatchFile{Line: at, Status: 'M'})
		cur = &out[len(out)-1]
	}
	for i, l := range lines {
		if oldLeft > 0 || newLeft > 0 {
			switch {
			case strings.HasPrefix(l, "+"):
				newLeft--
				continue
			case strings.HasPrefix(l, "-"):
				oldLeft--
				continue
			case strings.HasPrefix(l, " ") || l == "":
				oldLeft--
				newLeft--
				continue
			case strings.HasPrefix(l, `\`):
				continue
			}
			oldLeft, newLeft = 0, 0
		}
		switch {
		case strings.HasPrefix(l, "diff --git "):
			start(i)
			if a, b, ok := strings.Cut(l[len("diff --git "):], " b/"); ok {
				cur.Old, cur.New = strings.TrimPrefix(a, "a/"), b
			}
		case strings.HasPrefix(l, "--- "):
			if cur == nil || len(cur.Hunks) > 0 || cur.Line < i-6 {
				start(i)
			}
			cur.Old = stripSide(l[4:], "a/")
			if cur.Old == "" {
				cur.Status = 'A'
			}
		case strings.HasPrefix(l, "+++ ") && cur != nil:
			cur.New = stripSide(l[4:], "b/")
			if cur.New == "" {
				cur.Status = 'D'
			}
		case cur != nil && strings.HasPrefix(l, "new file mode"):
			cur.Status = 'A'
		case cur != nil && strings.HasPrefix(l, "deleted file mode"):
			cur.Status = 'D'
		case cur != nil && strings.HasPrefix(l, "rename from "):
			cur.Old, cur.Status = l[len("rename from "):], 'R'
		case cur != nil && strings.HasPrefix(l, "rename to "):
			cur.New, cur.Status = l[len("rename to "):], 'R'
		default:
			if h, ok := ParseHunkHeader(l); ok && cur != nil {
				h.Line = i
				cur.Hunks = append(cur.Hunks, h)
				oldLeft, newLeft = h.OldCount, h.NewCount
			}
		}
	}
	for i := range out {
		f := &out[i]
		switch f.Status {
		case 'A':
			f.Old = ""
		case 'D':
			f.New = ""
		}
		if f.Status == 'M' && f.Old != "" && f.New != "" && f.Old != f.New {
			f.Status = 'R'
		}
	}
	return out
}

func PatchTarget(files []PatchFile, lines []string, at int) (PatchFile, int, bool) {
	fi := -1
	for i, f := range files {
		if f.Line <= at {
			fi = i
		}
	}
	if fi < 0 {
		return PatchFile{}, 0, false
	}
	f := files[fi]
	hi := -1
	for i, h := range f.Hunks {
		if h.Line <= at {
			hi = i
		}
	}
	if hi < 0 {
		if len(f.Hunks) > 0 {
			return f, max(f.Hunks[0].NewStart-1, 0), true
		}
		return f, 0, true
	}
	h := f.Hunks[hi]
	n := h.NewStart
	if at == h.Line {
		return f, max(n-1, 0), true
	}
	for i := h.Line + 1; i < at && i < len(lines); i++ {
		if l := lines[i]; !strings.HasPrefix(l, "-") && !strings.HasPrefix(l, `\`) {
			n++
		}
	}
	return f, max(n-1, 0), true
}
