package history

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/gitstate"
)

type Reason string

const (
	Saved         Reason = "saved"
	BeforeEditing Reason = "before-editing"
	BeforeReload  Reason = "before-reload"
	Reloaded      Reason = "reloaded"
	BeforeRestore Reason = "before-restore"
	BeforeMerge   Reason = "before-merge"
	BeforeBulk    Reason = "before-bulk"
	Theirs        Reason = "theirs"
)

var reasonNotes = map[Reason]string{
	Saved:         "saved",
	BeforeEditing: "before your edits",
	BeforeReload:  "before reload from disk",
	Reloaded:      "theirs (from disk)",
	BeforeRestore: "before restoring a version",
	BeforeMerge:   "before merging",
	BeforeBulk:    "before an automatic change",
	Theirs:        "theirs (from disk)",
}

func (r Reason) Note() string {
	if note, ok := reasonNotes[r]; ok {
		return note
	}
	if find, with, ok := replacing(r); ok {
		return "before replacing “" + find + "” with “" + with + "”"
	}
	if author, ok := pulled(r); ok {
		return "before " + author + "’s changes (pulled)"
	}
	return "saved"
}

const pulledPrefix = "before-pulled."

func BeforePulled(author string) Reason {
	return Reason(pulledPrefix + hex.EncodeToString([]byte(clip(author))))
}

func (r Reason) Pulled() bool {
	_, ok := pulled(r)
	return ok
}

func pulled(r Reason) (string, bool) {
	rest, found := strings.CutPrefix(string(r), pulledPrefix)
	if !found {
		return "", false
	}
	author, err := hex.DecodeString(rest)
	if err != nil || len(author) == 0 {
		return "", false
	}
	return string(author), true
}

const (
	replacingPrefix = "before-replacing."
	replacingClip   = 24
)

func BeforeReplacing(find, with string) Reason {
	return Reason(replacingPrefix + hex.EncodeToString([]byte(clip(find))) + "." + hex.EncodeToString([]byte(clip(with))))
}

func replacing(r Reason) (find, with string, ok bool) {
	rest, found := strings.CutPrefix(string(r), replacingPrefix)
	if !found {
		return "", "", false
	}
	a, b, found := strings.Cut(rest, ".")
	f, errF := hex.DecodeString(a)
	w, errW := hex.DecodeString(b)
	if !found || errF != nil || errW != nil {
		return "", "", false
	}
	return string(f), string(w), true
}

func clip(s string) string {
	if len(s) <= replacingClip {
		return s
	}
	cut := replacingClip
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

type Version struct {
	ID     string
	At     time.Time
	Reason Reason
	Hash   string
	Size   int64
	Since  time.Time
}

func (v Version) Start() time.Time {
	if v.Since.IsZero() {
		return v.At
	}
	return v.Since
}

const (
	SaveGap     = time.Minute
	KeepAll     = 24 * time.Hour
	KeepHourly  = 7 * 24 * time.Hour
	KeepDaily   = 30 * 24 * time.Hour
	MaxVersions = 400
	MaxBytes    = 32 << 20
)

func Key(path string) string {
	sum := sha256.Sum256([]byte(path))
	return hex.EncodeToString(sum[:12])
}

func Hash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:8])
}

func NewVersion(at time.Time, reason Reason, data []byte) Version {
	return Version{Reason: reason, Hash: Hash(data), Size: int64(len(data))}.Retimed(at)
}

func Parse(id string, size int64) (Version, bool) {
	stamp, rest, ok := strings.Cut(id, "-")
	if !ok {
		return Version{}, false
	}
	cut := strings.LastIndexByte(rest, '-')
	if cut < 0 {
		return Version{}, false
	}
	stamp, sinceStamp, ranged := strings.Cut(stamp, sinceMark)
	nanos, err := strconv.ParseInt(stamp, 10, 64)
	if err != nil {
		return Version{}, false
	}
	v := Version{ID: id, At: time.Unix(0, nanos), Reason: Reason(rest[:cut]), Hash: rest[cut+1:], Size: size}
	if ranged {
		since, err := strconv.ParseInt(sinceStamp, 10, 64)
		if err != nil {
			return Version{}, false
		}
		v.Since = time.Unix(0, since)
	}
	return v, true
}

func Newest(versions []Version) []Version {
	out := slices.Clone(versions)
	slices.SortFunc(out, func(a, b Version) int {
		if c := b.At.Compare(a.At); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	return out
}

type Decision int

const (
	Skip Decision = iota
	Add
	Replace
)

func Decide(latest *Version, next Version, session time.Time) Decision {
	switch {
	case latest == nil:
		return Add
	case latest.Hash == next.Hash:
		return Skip
	case next.Reason == Saved && latest.Reason == Saved && !latest.Start().Before(session) && next.At.Sub(latest.Start()) < SaveGap:
		return Replace
	}
	return Add
}

const (
	smallestLoss     = 8
	substantialLoss  = 24
	largeLossPercent = 30
)

func Lost(before, after []byte) int {
	left := map[string]int{}
	for _, w := range words(after) {
		left[w]++
	}
	lost := 0
	for _, w := range words(before) {
		if left[w] > 0 {
			left[w]--
			continue
		}
		lost += len(w)
	}
	return lost
}

func words(data []byte) []string {
	var out []string
	start := -1
	for i, r := range string(data) {
		inWord := unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
		single := inWord && unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Thai)
		if start >= 0 && (!inWord || single) {
			out = append(out, string(data[start:i]))
			start = -1
		}
		switch {
		case single:
			out = append(out, string(r))
		case inWord && start < 0:
			start = i
		}
	}
	if start >= 0 {
		out = append(out, string(data[start:]))
	}
	return out
}

func total(ws []string) int {
	n := 0
	for _, w := range ws {
		n += len(w)
	}
	return n
}

func RemovesMuch(before, after []byte) bool {
	lost := Lost(before, after)
	return lost > substantialLoss || lost >= smallestLoss && lost*100 > total(words(before))*largeLossPercent
}

func Coalesce(decision Decision, sealed bool, removesMuch func() bool) Decision {
	if decision == Replace && (sealed || removesMuch()) {
		return Add
	}
	return decision
}

const sinceMark = "."

func (v Version) Retimed(at time.Time) Version {
	v.At = at
	stamp := strconv.FormatInt(at.UnixNano(), 10)
	if !v.Since.IsZero() && v.Since.Before(at) {
		stamp += sinceMark + strconv.FormatInt(v.Since.UnixNano(), 10)
	}
	v.ID = stamp + "-" + string(v.Reason) + "-" + v.Hash
	return v
}

func Prune(versions []Version, now time.Time) (drop []Version) {
	var total int64
	hours, days := map[int64]bool{}, map[int64]bool{}
	kept := 0
	for _, v := range Newest(versions) {
		age := now.Sub(v.At)
		keep := true
		switch {
		case age > KeepDaily:
			keep = false
		case age > KeepHourly:
			day := v.At.Unix() / 86400
			keep = !days[day]
			days[day] = true
		case age > KeepAll:
			hour := v.At.Unix() / 3600
			keep = !hours[hour]
			hours[hour] = true
		}
		if keep && (kept >= MaxVersions || total+v.Size > MaxBytes) && kept > 0 {
			keep = false
		}
		if !keep {
			drop = append(drop, v)
			continue
		}
		kept++
		total += v.Size
	}
	return drop
}

func Label(now time.Time, v Version) string {
	return gitstate.VersionTime(now, v.At) + " · " + v.Reason.Note()
}

func Day(now, then time.Time) string {
	then = then.In(now.Location())
	start := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	days := int(start(now).Sub(start(then)).Hours()/24 + 0.5)
	switch {
	case days == 0:
		return "Today"
	case days == 1:
		return "Yesterday"
	case days > 1 && days < 7:
		return then.Format("Monday")
	case then.Year() == now.Year():
		return then.Format("2 Jan")
	}
	return then.Format("2 Jan 2006")
}

func days(d time.Duration) int { return int(d / (24 * time.Hour)) }

func Summary() string {
	return "kept " + strconv.Itoa(days(KeepDaily)) + " days"
}

func Retention() string {
	return "Every save is kept for a day, then one an hour for " + strconv.Itoa(days(KeepHourly)) + " days and one a day for " + strconv.Itoa(days(KeepDaily)) + " days."
}
