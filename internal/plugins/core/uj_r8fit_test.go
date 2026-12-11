package core

import (
	"testing"
	"time"

	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

func r8fitLoaded(v *version, text string) *version {
	v.text, v.loaded = text, true
	return v
}

func r8fitCommit(at time.Time, text string) *version {
	return r8fitLoaded(&version{EarlierVersion: plugin.EarlierVersion{At: at, When: "commit"}}, text)
}

func TestR8FitSavesIdenticalToACommitAreHidden(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	committed := "server {\n  listen 80;\n}\n"
	saves := []*version{
		r8fitLoaded(at(base, 4), committed),
		r8fitLoaded(at(base, 2), committed),
		r8fitLoaded(at(base, 0), "server {\n}\n"),
	}
	rows := sittings(append(saves, r8fitCommit(base.Add(-time.Hour), committed)))
	kept := keepChanged(rows, []string{"server {", "  listen 8080;", "}"})
	var locals, commits int
	for _, row := range kept {
		for _, v := range append([]*version{row}, row.others...) {
			if v.local {
				locals++
				if v.text == committed {
					t.Errorf("a save identical to the commit is still listed")
				}
			} else {
				commits++
			}
		}
	}
	if locals != 1 || commits != 1 {
		t.Fatalf("kept %d saves and %d commits, want 1 and 1", locals, commits)
	}
}

func TestR8FitSavesDifferentFromEveryCommitStay(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	rows := sittings([]*version{
		r8fitLoaded(at(base, 30), "Kapitel 1\nEinleitung\n"),
		r8fitLoaded(at(base, 0), "Kapitel 1\n"),
		r8fitCommit(base.Add(-time.Hour), "Gliederung\n"),
	})
	kept := keepChanged(rows, []string{"Kapitel 1", "Einleitung", "Methoden"})
	total := 0
	for _, row := range kept {
		total += 1 + len(row.others)
	}
	if total != 3 {
		t.Fatalf("kept %d versions, want all 3", total)
	}
}

func TestR8FitVersionRowsFitBesideTheirHintAt80Columns(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	v := at(now.Add(-26*time.Hour), 0)
	v.saves, v.start = 12, v.At.Add(-110*time.Minute)
	hint := changeSize("a b c", "a b c d e f g h i j k l m n o p q r s t u v w x y z", false)
	if width := len([]rune(v.label(now))) + len([]rune(hint)) + 4; width > 72 {
		t.Fatalf("%q and %q need %d columns", v.label(now), hint, width)
	}
}

func TestUJPulledVersionsAreNeverHidden(t *testing.T) {
	base := time.Date(2026, 12, 9, 9, 0, 0, 0, time.Local)
	committed := "# Plan\n\nIntro by Noor.\n"
	for _, author := range []string{"Noor Haddad", "Jürgen", "李雷"} {
		pulled := r8fitLoaded(at(base, 10), committed)
		pulled.reason = history.BeforePulled(author)
		same := r8fitLoaded(at(base, 20), "# Plan\n\nIntro line.\n")
		same.reason = history.BeforePulled(author)
		rows := sittings([]*version{same, pulled, r8fitCommit(base.Add(-time.Hour), committed)})
		kept := keepChanged(rows, []string{"# Plan", "", "Intro line."})
		found := 0
		for _, row := range kept {
			for _, v := range append([]*version{row}, row.others...) {
				if v.reason.Pulled() {
					found++
				}
			}
		}
		if found != 2 {
			t.Fatalf("%s: %d of 2 pulled versions listed", author, found)
		}
	}
}
