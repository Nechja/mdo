package ui

import "testing"

func TestUJSetupRenameFollowMatchesFoldersAndSkipsTheTrash(t *testing.T) {
	for _, tc := range []struct {
		value, from, to, want string
		anyCase, hit          bool
	}{
		{"journal", "journal", "Diary", "Diary", false, true},
		{"Templates/Day.md", "Templates", "Forms", "Forms/Day.md", false, true},
		{"templates", "Templates", "Forms", "Forms", true, true},
		{"journal2", "journal", "Diary", "", false, false},
		{"", "journal", "Diary", "", false, false},
	} {
		got, hit := movedTo(tc.value, tc.from, tc.to, tc.anyCase)
		if got != tc.want || hit != tc.hit {
			t.Errorf("movedTo(%q, %q, %q) = %q, %v", tc.value, tc.from, tc.to, got, hit)
		}
	}
	for rel, skip := range map[string]bool{".trash/journal": true, "/elsewhere/journal": true, "a/.hidden": true, "Diary": false, "notes/Diary": false} {
		if hiddenOrOutside(rel) != skip {
			t.Errorf("hiddenOrOutside(%q) = %v", rel, !skip)
		}
	}
}
