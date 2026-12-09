package theme

func (r *Registry) Remove(id string) bool {
	n := NormalizeID(id)
	r.mu.Lock()
	defer r.mu.Unlock()
	at, ok := r.byID[n]
	if !ok {
		return false
	}
	r.themes = append(r.themes[:at:at], r.themes[at+1:]...)
	delete(r.byID, n)
	for i := at; i < len(r.themes); i++ {
		r.byID[r.themes[i].ID] = i
	}
	return true
}
