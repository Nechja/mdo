package app

import (
	"testing"

	"mdoffice/internal/core/settings"
)

func TestUJSetupGuideAnswerSurvivesASecondWindowSavingItsSession(t *testing.T) {
	for _, tc := range []struct{ disk, mine, want string }{
		{settings.SetupGuideDone, "", settings.SetupGuideDone},
		{settings.SetupGuideSkipped, settings.SetupGuidePending, settings.SetupGuideSkipped},
		{settings.SetupGuidePending, settings.SetupGuideDone, settings.SetupGuideDone},
		{"", settings.SetupGuidePending, settings.SetupGuidePending},
		{settings.SetupGuideSkipped, settings.SetupGuideDone, settings.SetupGuideDone},
	} {
		got := MergeSession(settings.Session{SetupGuide: tc.disk}, settings.Session{SetupGuide: tc.mine}, "/notes").SetupGuide
		if got != tc.want {
			t.Errorf("disk %q, mine %q: %q, want %q", tc.disk, tc.mine, got, tc.want)
		}
	}
}
