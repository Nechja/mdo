package plugin

type OpenTasks struct {
	List func() []string
}

const openTasksKey = "plugin.open-tasks"

func OpenTasksOf(h sharer) *OpenTasks {
	return sharedOf(h, openTasksKey, func() *OpenTasks { return &OpenTasks{} })
}

func SetOpenTasks(h deactivateHost, list func() []string) {
	ot := OpenTasksOf(h)
	ot.List = list
	h.AddDeactivateHook(func() { ot.List = nil })
}
