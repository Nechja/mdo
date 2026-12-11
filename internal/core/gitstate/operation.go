package gitstate

import (
	"strconv"
	"strings"
)

type OpKind int

const (
	OpNone OpKind = iota
	OpMerge
	OpRebase
	OpCherryPick
	OpRevert
)

type Operation struct {
	Kind    OpKind
	Branch  string
	Onto    string
	Commit  string
	Merging string
	Step    int
	Total   int
	Author  string
	Subject string
}

func ParseOperation(read func(name string) (string, bool)) Operation {
	field := func(name string) string {
		s, _ := read(name)
		return strings.TrimSpace(s)
	}
	has := func(name string) bool { _, ok := read(name); return ok }
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		if !has(dir + "/head-name") {
			continue
		}
		o := Operation{Kind: OpRebase, Onto: field(dir + "/onto")}
		if head := field(dir + "/head-name"); head != "detached HEAD" {
			o.Branch = strings.TrimPrefix(head, "refs/heads/")
		}
		step, total := "msgnum", "end"
		if dir == "rebase-apply" {
			step, total = "next", "last"
		}
		o.Step, _ = strconv.Atoi(field(dir + "/" + step))
		o.Total, _ = strconv.Atoi(field(dir + "/" + total))
		o.Commit = field("REBASE_HEAD")
		if o.Commit == "" {
			o.Commit = field(dir + "/stopped-sha")
		}
		return o
	}
	switch {
	case has("MERGE_HEAD"):
		return Operation{Kind: OpMerge, Commit: firstField(field("MERGE_HEAD")), Merging: mergedName(field("MERGE_MSG"))}
	case has("CHERRY_PICK_HEAD"):
		return Operation{Kind: OpCherryPick, Commit: field("CHERRY_PICK_HEAD")}
	case has("REVERT_HEAD"):
		return Operation{Kind: OpRevert, Commit: field("REVERT_HEAD")}
	}
	return Operation{}
}

func firstField(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

func mergedName(msg string) string {
	first, _, _ := strings.Cut(msg, "\n")
	rest, ok := "", false
	for _, prefix := range []string{"Merge branch '", "Merge remote-tracking branch '", "Merge tag '", "Merge commit '"} {
		if after, found := strings.CutPrefix(first, prefix); found {
			rest, ok = after, true
			break
		}
	}
	if !ok {
		return ""
	}
	name, _, ok := strings.Cut(rest, "'")
	if !ok {
		return ""
	}
	return name
}

func (o Operation) Active() bool { return o.Kind != OpNone }

func (o Operation) Noun() string {
	switch o.Kind {
	case OpMerge:
		return "merge"
	case OpRebase:
		return "rebase"
	case OpCherryPick:
		return "cherry-pick"
	case OpRevert:
		return "revert"
	}
	return ""
}

func (o Operation) Title() string {
	n := o.Noun()
	if n == "" {
		return ""
	}
	return strings.ToUpper(n[:1]) + n[1:]
}

func (o Operation) verb() string {
	switch o.Kind {
	case OpMerge:
		return "Merging"
	case OpRebase:
		return "Rebasing"
	case OpCherryPick:
		return "Cherry-picking"
	case OpRevert:
		return "Reverting"
	}
	return ""
}

func (o Operation) CanSkip() bool { return o.Kind != OpMerge && o.Kind != OpNone }

func (o Operation) short() string {
	if len(o.Commit) > 7 {
		return o.Commit[:7]
	}
	return o.Commit
}

func (o Operation) Progress(branch string) string {
	switch o.Kind {
	case OpNone:
		return ""
	case OpRebase:
		text := "Rebasing"
		if o.Branch != "" {
			text += " " + o.Branch
		}
		if o.Total > 0 && o.Step > 0 {
			text += " " + strconv.Itoa(min(o.Step, o.Total)) + "/" + strconv.Itoa(o.Total)
		}
		return text
	case OpMerge:
		text := "Merging"
		if o.Merging != "" {
			text += " " + o.Merging
		}
		if branch != "" {
			text += " into " + branch
		}
		return text
	}
	text := o.verb()
	if o.Subject != "" {
		text += " “" + o.Subject + "”"
	} else if s := o.short(); s != "" {
		text += " " + s
	}
	return text
}

func (o Operation) Finished() string {
	if o.Kind == OpNone {
		return ""
	}
	return o.Title() + " finished"
}

func (o Operation) Sides() (yours, theirs Resolution) {
	if o.Kind == OpRebase {
		return AcceptIncoming, AcceptCurrent
	}
	return AcceptCurrent, AcceptIncoming
}

func (o Operation) YoursLabel(branch string) string {
	switch o.Kind {
	case OpRebase:
		if o.Subject != "" {
			return "your commit “" + o.Subject + "”"
		}
		return "your commit"
	}
	return "yours (" + nonEmptyName(branch, "this branch") + ")"
}

func (o Operation) TheirsLabel() string {
	by := ""
	if o.Author != "" {
		by = o.Author + ", "
	}
	switch o.Kind {
	case OpRebase:
		return "theirs (" + by + nonEmptyName(o.Onto, "upstream") + ", being rebased onto)"
	case OpMerge:
		return "theirs (" + by + nonEmptyName(o.Merging, o.short()) + ")"
	case OpCherryPick:
		if o.Subject != "" {
			return "theirs (" + by + "picked “" + o.Subject + "”)"
		}
		return "theirs (" + by + "picked " + o.short() + ")"
	case OpRevert:
		return "the revert of " + nonEmptyName(o.Subject, o.short())
	}
	return "theirs"
}

func nonEmptyName(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}
