package plugin

type CompareRequest struct {
	Title       string
	BeforeLabel string
	AfterLabel  string
	Before      string
	After       string
	Language    string
	Doc         Document
	Restore     bool
	UseLabel    string
	KeepLabel   string
	StartChange int
	OnOpenLine  func(line int)
	Actions     []CompareAction
	OnClose     func()
}

type CompareAction struct {
	Key   string
	Label string
	Run   func(c CompareChange)
}

type CompareChange struct {
	Index                  int
	BeforeStart, BeforeEnd int
	AfterStart, AfterEnd   int
}
