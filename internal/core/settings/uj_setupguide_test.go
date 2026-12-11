package settings

import "testing"

func TestUJSetupGuideShowsOnlyOnAFirstLaunchInANotesFolder(t *testing.T) {
	for _, tc := range []struct {
		name   string
		launch FirstLaunch
		show   bool
		after  string
	}{
		{"brand new, notes folder", FirstLaunch{ConfigCreated: true}, true, ""},
		{"brand new, code project", FirstLaunch{ConfigCreated: true, CodeProject: true}, false, SetupGuidePending},
		{"brand new, opening a file", FirstLaunch{ConfigCreated: true, OpensFiles: true}, false, SetupGuidePending},
		{"waiting, notes folder", FirstLaunch{State: SetupGuidePending}, true, SetupGuidePending},
		{"waiting, code project again", FirstLaunch{State: SetupGuidePending, CodeProject: true}, false, SetupGuidePending},
		{"settings already there", FirstLaunch{}, false, ""},
		{"settings already there, code project", FirstLaunch{CodeProject: true}, false, ""},
		{"finished before", FirstLaunch{State: SetupGuideDone}, false, SetupGuideDone},
		{"skipped before", FirstLaunch{State: SetupGuideSkipped}, false, SetupGuideSkipped},
		{"settings deleted after finishing", FirstLaunch{ConfigCreated: true, State: SetupGuideDone}, false, SetupGuideDone},
		{"settings deleted after skipping", FirstLaunch{ConfigCreated: true, State: SetupGuideSkipped}, false, SetupGuideSkipped},
	} {
		if got := tc.launch.ShowSetupGuide(); got != tc.show {
			t.Errorf("%s: show = %v, want %v", tc.name, got, tc.show)
		}
		if got := tc.launch.StateAfterLaunch(); got != tc.after {
			t.Errorf("%s: state after = %q, want %q", tc.name, got, tc.after)
		}
	}
}
