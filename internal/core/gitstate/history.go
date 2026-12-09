package gitstate

import (
	"bytes"
	"strconv"
	"strings"
	"time"
)

type Commit struct {
	Hash    string
	Short   string
	Author  string
	Email   string
	When    time.Time
	Subject string
}

func (c Commit) Uncommitted() bool { return strings.Trim(c.Hash, "0") == "" }

const LogFormat = "%H%x1f%h%x1f%an%x1f%ae%x1f%at%x1f%s"

func ParseLog(data []byte) []Commit {
	var out []Commit
	for _, record := range bytes.Split(data, []byte{0}) {
		r := strings.TrimLeft(string(record), "\n")
		if r == "" {
			continue
		}
		f := strings.SplitN(r, "\x1f", 6)
		if len(f) < 6 {
			continue
		}
		out = append(out, Commit{Hash: f[0], Short: f[1], Author: f[2], Email: f[3], When: unix(f[4]), Subject: f[5]})
	}
	return out
}

func unix(s string) time.Time {
	sec, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(sec, 0)
}

type BlameLine struct {
	Commit *Commit
	Line   int
	Text   string
}

func ParseBlame(data []byte) []BlameLine {
	commits := map[string]*Commit{}
	var out []BlameLine
	var cur *Commit
	final := 0
	for _, raw := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(raw, "\t") {
			if cur != nil {
				out = append(out, BlameLine{Commit: cur, Line: final, Text: raw[1:]})
			}
			continue
		}
		f := strings.Fields(raw)
		if len(f) >= 3 && len(f[0]) >= 40 && isHex(f[0]) {
			c, ok := commits[f[0]]
			if !ok {
				c = &Commit{Hash: f[0], Short: f[0][:min(8, len(f[0]))]}
				commits[f[0]] = c
			}
			cur = c
			final, _ = strconv.Atoi(f[2])
			final--
			continue
		}
		if cur == nil {
			continue
		}
		key, value, _ := strings.Cut(raw, " ")
		switch key {
		case "author":
			cur.Author = value
		case "author-mail":
			cur.Email = strings.Trim(value, "<>")
		case "author-time":
			cur.When = unix(value)
		case "summary":
			cur.Subject = value
		}
	}
	return out
}

func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

type Ref struct {
	Name     string
	Full     string
	Current  bool
	Remote   bool
	Upstream string
	Track    string
	Short    string
	When     time.Time
	Subject  string
}

const RefFormat = "%(HEAD)%1f%(refname)%1f%(refname:short)%1f%(upstream:short)%1f%(upstream:track)%1f%(objectname:short)%1f%(committerdate:unix)%1f%(contents:subject)"

func ParseRefs(data []byte) []Ref {
	var out []Ref
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.SplitN(line, "\x1f", 8)
		if len(f) < 8 {
			continue
		}
		if strings.HasSuffix(f[1], "/HEAD") {
			continue
		}
		out = append(out, Ref{
			Current: f[0] == "*", Full: f[1], Name: f[2], Remote: strings.HasPrefix(f[1], "refs/remotes/"),
			Upstream: f[3], Track: f[4], Short: f[5], When: unix(f[6]), Subject: f[7],
		})
	}
	return out
}

func Ago(now, then time.Time) string {
	if then.IsZero() {
		return ""
	}
	d := now.Sub(then)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return plural(int(d/time.Minute), "minute") + " ago"
	case d < 24*time.Hour:
		return plural(int(d/time.Hour), "hour") + " ago"
	case d < 30*24*time.Hour:
		return plural(int(d/(24*time.Hour)), "day") + " ago"
	case d < 365*24*time.Hour:
		return plural(int(d/(30*24*time.Hour)), "month") + " ago"
	}
	return plural(int(d/(365*24*time.Hour)), "year") + " ago"
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return strconv.Itoa(n) + " " + unit + "s"
}
