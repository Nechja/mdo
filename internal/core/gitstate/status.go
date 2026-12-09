package gitstate

import (
	"bytes"
	"errors"
	"sort"
	"strconv"
	"strings"
)

type EntryKind int

const (
	Ordinary EntryKind = iota
	Renamed
	Copied
	Unmerged
	Untracked
	Ignored
)

type FileState int

const (
	Clean FileState = iota
	Modified
	Added
	Deleted
	RenamedState
	Untrack
	Conflicted
	TypeChanged
)

func (s FileState) Letter() string {
	switch s {
	case Modified:
		return "M"
	case Added:
		return "A"
	case Deleted:
		return "D"
	case RenamedState:
		return "R"
	case Untrack:
		return "U"
	case Conflicted:
		return "!"
	case TypeChanged:
		return "T"
	}
	return ""
}

func (s FileState) Word() string {
	switch s {
	case Modified:
		return "Modified"
	case Added:
		return "Added"
	case Deleted:
		return "Deleted"
	case RenamedState:
		return "Renamed"
	case Untrack:
		return "Untracked"
	case Conflicted:
		return "Conflict"
	case TypeChanged:
		return "Type changed"
	}
	return ""
}

type Entry struct {
	Kind      EntryKind
	X, Y      byte
	Path      string
	Orig      string
	Submodule bool
}

type Branch struct {
	OID      string
	Head     string
	Detached bool
	Initial  bool
	Upstream string
	Ahead    int
	Behind   int
	Tracking bool
}

type Status struct {
	Branch  Branch
	Entries []Entry
	Stash   int
	index   map[string]int
}

var ErrMalformed = errors.New("malformed git status output")

func ParseStatus(data []byte) (Status, error) {
	var s Status
	fields := bytes.Split(data, []byte{0})
	for i := 0; i < len(fields); i++ {
		record := string(fields[i])
		if record == "" {
			continue
		}
		switch record[0] {
		case '#':
			s.header(record)
		case '1':
			e, ok := ordinary(record)
			if !ok {
				return Status{}, ErrMalformed
			}
			s.Entries = append(s.Entries, e)
		case '2':
			e, ok := renamed(record)
			if !ok || i+1 >= len(fields) {
				return Status{}, ErrMalformed
			}
			i++
			e.Orig = string(fields[i])
			s.Entries = append(s.Entries, e)
		case 'u':
			e, ok := unmerged(record)
			if !ok {
				return Status{}, ErrMalformed
			}
			s.Entries = append(s.Entries, e)
		case '?', '!':
			if len(record) < 3 {
				return Status{}, ErrMalformed
			}
			kind := Untracked
			if record[0] == '!' {
				kind = Ignored
			}
			s.Entries = append(s.Entries, Entry{Kind: kind, X: record[0], Y: record[0], Path: record[2:]})
		default:
			return Status{}, ErrMalformed
		}
	}
	sort.SliceStable(s.Entries, func(i, j int) bool { return s.Entries[i].Path < s.Entries[j].Path })
	return s, nil
}

func (s *Status) header(record string) {
	key, value, _ := strings.Cut(strings.TrimPrefix(record, "# "), " ")
	switch key {
	case "branch.oid":
		s.Branch.OID = value
		s.Branch.Initial = value == "(initial)"
	case "branch.head":
		s.Branch.Head = value
		s.Branch.Detached = value == "(detached)"
	case "branch.upstream":
		s.Branch.Upstream = value
	case "branch.ab":
		ahead, behind, ok := strings.Cut(value, " ")
		if !ok {
			return
		}
		a, errA := strconv.Atoi(strings.TrimPrefix(ahead, "+"))
		b, errB := strconv.Atoi(strings.TrimPrefix(behind, "-"))
		if errA == nil && errB == nil {
			s.Branch.Ahead, s.Branch.Behind, s.Branch.Tracking = a, b, true
		}
	case "stash":
		s.Stash, _ = strconv.Atoi(value)
	}
}

func splitRecord(record string, n int) ([]string, bool) {
	parts := strings.SplitN(record, " ", n)
	return parts, len(parts) == n && len(parts[1]) == 2
}

func ordinary(record string) (Entry, bool) {
	p, ok := splitRecord(record, 9)
	if !ok {
		return Entry{}, false
	}
	return Entry{Kind: Ordinary, X: p[1][0], Y: p[1][1], Path: p[8], Submodule: p[2][0] == 'S'}, true
}

func renamed(record string) (Entry, bool) {
	p, ok := splitRecord(record, 10)
	if !ok {
		return Entry{}, false
	}
	kind := Renamed
	if strings.HasPrefix(p[8], "C") {
		kind = Copied
	}
	return Entry{Kind: kind, X: p[1][0], Y: p[1][1], Path: p[9], Submodule: p[2][0] == 'S'}, true
}

func unmerged(record string) (Entry, bool) {
	p, ok := splitRecord(record, 11)
	if !ok {
		return Entry{}, false
	}
	return Entry{Kind: Unmerged, X: p[1][0], Y: p[1][1], Path: p[10], Submodule: p[2][0] == 'S'}, true
}

func (e Entry) Staged() bool {
	return (e.Kind == Ordinary || e.Kind == Renamed || e.Kind == Copied) && e.X != '.'
}

func (e Entry) Unstaged() bool {
	return (e.Kind == Ordinary || e.Kind == Renamed || e.Kind == Copied) && e.Y != '.'
}

func (e Entry) Conflict() bool { return e.Kind == Unmerged }

func (e Entry) Untracked() bool { return e.Kind == Untracked }

func letterState(c byte) FileState {
	switch c {
	case 'M':
		return Modified
	case 'A':
		return Added
	case 'D':
		return Deleted
	case 'R', 'C':
		return RenamedState
	case 'T':
		return TypeChanged
	}
	return Clean
}

func (e Entry) StagedState() FileState { return letterState(e.X) }

func (e Entry) WorkState() FileState { return letterState(e.Y) }

func (e Entry) State() FileState {
	switch e.Kind {
	case Unmerged:
		return Conflicted
	case Untracked:
		return Untrack
	case Ignored:
		return Clean
	}
	if w := e.WorkState(); w != Clean {
		if w == Modified && (e.X == 'A') {
			return Added
		}
		return w
	}
	return e.StagedState()
}

func (s *Status) Staged() []Entry { return s.filter(Entry.Staged) }

func (s *Status) Unstaged() []Entry { return s.filter(Entry.Unstaged) }

func (s *Status) Untracked() []Entry { return s.filter(Entry.Untracked) }

func (s *Status) Conflicts() []Entry { return s.filter(Entry.Conflict) }

func (s *Status) filter(keep func(Entry) bool) []Entry {
	var out []Entry
	for _, e := range s.Entries {
		if keep(e) {
			out = append(out, e)
		}
	}
	return out
}

func (s *Status) Dirty() int {
	n := 0
	for _, e := range s.Entries {
		if e.Kind != Ignored {
			n++
		}
	}
	return n
}

func (s *Status) Lookup(path string) (Entry, bool) {
	if s.index == nil {
		s.index = make(map[string]int, len(s.Entries))
		for i, e := range s.Entries {
			s.index[e.Path] = i
		}
	}
	i, ok := s.index[path]
	if !ok {
		return Entry{}, false
	}
	return s.Entries[i], true
}

func (b Branch) Name() string {
	switch {
	case b.Detached && len(b.OID) >= 7:
		return b.OID[:7]
	case b.Detached:
		return "detached"
	}
	return b.Head
}
