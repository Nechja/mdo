package plugin

type OpenTasks struct {
	List func() []string
}

const openTasksKey = "plugin.open-tasks"

func OpenTasksOf(h sharer) *OpenTasks {
	return h.Shared(openTasksKey, func() any { return &OpenTasks{} }).(*OpenTasks)
}

func SetOpenTasks(h Host, list func() []string) {
	ot := OpenTasksOf(h)
	ot.List = list
	h.AddDeactivateHook(func() { ot.List = nil })
}
