package settings

const (
	SetupGuidePending = "pending"
	SetupGuideDone    = "done"
	SetupGuideSkipped = "skipped"
)

type FirstLaunch struct {
	ConfigCreated bool
	State         string
	CodeProject   bool
	OpensFiles    bool
}

func SetupGuideSettled(state string) bool {
	return state == SetupGuideDone || state == SetupGuideSkipped
}

func (f FirstLaunch) due() bool {
	return !SetupGuideSettled(f.State) && (f.ConfigCreated || f.State == SetupGuidePending)
}

func (f FirstLaunch) ShowSetupGuide() bool {
	return f.due() && !f.CodeProject && !f.OpensFiles
}

func (f FirstLaunch) StateAfterLaunch() string {
	if f.due() && !f.ShowSetupGuide() {
		return SetupGuidePending
	}
	return f.State
}
