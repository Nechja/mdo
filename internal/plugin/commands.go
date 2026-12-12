package plugin

func (r *Registry) reindexCommands() {
	r.commandIndex = map[string]int{}
	for i, c := range r.commands {
		r.commandIndex[c.value.ID] = i
	}
}

func (r *Registry) AddCommand(owner string, c Command) {
	if i, exists := r.commandIndex[c.ID]; exists {
		r.commands[i] = owned[Command]{owner: owner, value: c}
		return
	}
	r.commandIndex[c.ID] = len(r.commands)
	r.commands = append(r.commands, owned[Command]{owner: owner, value: c})
}

func (r *Registry) Command(id string) (Command, bool) {
	i, ok := r.commandIndex[id]
	if !ok {
		return Command{}, false
	}
	return r.commands[i].value, true
}

func (r *Registry) Commands() []Command {
	out := make([]Command, len(r.commands))
	for i, c := range r.commands {
		out[i] = c.value
	}
	return out
}

func (r *Registry) CommandEnabled(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok {
		return false
	}
	c := r.commands[i]
	if c.value.Enabled == nil {
		return true
	}
	enabled := false
	r.Guard(c.owner, func() { enabled = c.value.Enabled() })
	return enabled
}

func (r *Registry) CommandReason(id string) string {
	i, ok := r.commandIndex[id]
	if !ok || r.commands[i].value.Reason == nil {
		return ""
	}
	c := r.commands[i]
	reason := ""
	r.Guard(c.owner, func() { reason = c.value.Reason() })
	return reason
}

func (r *Registry) CommandChecked(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok || r.commands[i].value.Checked == nil {
		return false
	}
	c := r.commands[i]
	checked := false
	r.Guard(c.owner, func() { checked = c.value.Checked() })
	return checked
}

func (r *Registry) RunCommand(id string) bool {
	i, ok := r.commandIndex[id]
	if !ok {
		return false
	}
	c := r.commands[i]
	if c.value.Run == nil || !r.CommandEnabled(id) {
		return false
	}
	return r.Guard(c.owner, c.value.Run)
}
