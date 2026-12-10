package merge

import "testing"

func TestUJMergeCountsParagraphsEditedOnBothSides(t *testing.T) {
	base := []string{"# One", "", "She left at dawn.", "The road was long.", "It rained.", "", "They came home."}
	for name, tc := range map[string]struct {
		mine, theirs []string
		shared       int
	}{
		"different paragraphs": {
			[]string{"# One", "", "She left at dawn. Rain followed.", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left at dawn.", "The road was long.", "It rained.", "", "They came home late."}, 0},
		"same sentence-split line": {
			[]string{"# One", "", "She left at grey dawn.", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left at dawn.", "The road was very long.", "It rained.", "", "They came home."}, 1},
		"lines of one wrapped paragraph": {
			[]string{"# One", "", "She left at first light.", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left at dawn.", "The road was long.", "It poured.", "", "They came home."}, 1},
		"line added to the end of a paragraph": {
			[]string{"# One", "", "She left at dawn!", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left at dawn.", "The road was long.", "It rained.", "Then snow.", "", "They came home."}, 1},
		"heading and last paragraph": {
			[]string{"# Two", "", "She left at dawn.", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left at dawn.", "The road was long.", "It rained.", "", "They came."}, 0},
		"same edit both sides": {
			[]string{"# One", "", "She left.", "The road was long.", "It rained.", "", "They came home."},
			[]string{"# One", "", "She left.", "The road was long.", "It rained.", "", "They came home."}, 0},
	} {
		r := Three(base, tc.mine, tc.theirs, true)
		if r.Conflicts != 0 || r.Shared != tc.shared {
			t.Errorf("%s: conflicts %d shared %d, want 0 and %d", name, r.Conflicts, r.Shared, tc.shared)
		}
	}
	sentences := []string{"It rained on Tuesday. We stayed in and read."}
	r := Three(sentences, []string{"It rained on grey Tuesday. We stayed in and read."}, []string{"It rained on Tuesday. We stayed in and read books."}, true)
	if r.Conflicts != 0 || r.Shared != 1 || r.Mine[0] != "It rained on grey Tuesday. We stayed in and read books." {
		t.Fatalf("sentence merge in one paragraph: %+v", r)
	}
}
