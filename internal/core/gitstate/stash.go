package gitstate

import (
	"strconv"
	"strings"
	"time"
)

type Stash struct {
	Ref     string
	At      time.Time
	Message string
}

func ParseStashes(data []byte) []Stash {
	var out []Stash
	for _, record := range strings.Split(string(data), "\x00") {
		record = strings.Trim(record, "\n")
		f := strings.SplitN(record, "\x1f", 3)
		if len(f) < 3 || !strings.HasPrefix(f[0], "stash@{") {
			continue
		}
		s := Stash{Ref: f[0], Message: f[2]}
		if sec, err := strconv.ParseInt(f[1], 10, 64); err == nil {
			s.At = time.Unix(sec, 0)
		}
		out = append(out, s)
	}
	return out
}

func (s Stash) Title() string {
	msg := s.Message
	if _, rest, ok := strings.Cut(msg, ": "); ok && (strings.HasPrefix(msg, "On ") || strings.HasPrefix(msg, "WIP on ")) {
		msg = rest
	}
	return msg
}
