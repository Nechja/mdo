package ui

import (
	"fmt"
	"runtime/debug"
	"sync"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/internal/plugin"
)

type timerMsg struct{ id int }

type asyncMsg struct {
	owner  string
	done   func(result any)
	result any
	panic  any
	stack  string
}

type commandMsg struct {
	owner string
	done  func(msg tea.Msg)
	msg   tea.Msg
}

type timer struct {
	owner string
	fn    func()
}

type scheduler struct {
	seq    int
	timers map[int]timer
	idle   map[int]bool
}

func (s *scheduler) after(m *Model, owner string, d time.Duration, fn func()) (cancel func()) {
	if s.timers == nil {
		s.timers = map[int]timer{}
	}
	s.seq++
	id := s.seq
	s.timers[id] = timer{owner: owner, fn: fn}
	m.queue(tea.Tick(d, func(time.Time) tea.Msg { return timerMsg{id: id} }))
	return func() { delete(s.timers, id) }
}

func (s *scheduler) fire(m *Model, id int) {
	t, ok := s.timers[id]
	if !ok {
		return
	}
	delete(s.timers, id)
	if t.owner == shellOwner {
		t.fn()
		return
	}
	m.registry.Guard(t.owner, t.fn)
}

func (s *scheduler) cancelOwner(owner string) {
	for id, t := range s.timers {
		if t.owner == owner {
			delete(s.timers, id)
		}
	}
}

func (m *Model) runAsync(owner string, work func() any, done func(result any)) {
	m.queue(func() (msg tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				msg = asyncMsg{owner: owner, panic: r, stack: string(debug.Stack())}
			}
		}()
		return asyncMsg{owner: owner, done: done, result: work()}
	})
}

func (m *Model) finishAsync(msg asyncMsg) {
	if msg.panic != nil {
		m.registry.Guard(msg.owner, func() { panic(fmt.Sprintf("%v\n%s", msg.panic, msg.stack)) })
		return
	}
	if msg.done != nil {
		m.registry.Guard(msg.owner, func() { msg.done(msg.result) })
	}
}

func (m *Model) post(fn func()) {
	q := &m.posts
	q.mu.Lock()
	q.fns = append(q.fns, fn)
	start := !q.sending
	q.sending = true
	q.mu.Unlock()
	if !start {
		return
	}
	if m.program != nil {
		go m.sendPosts()
		return
	}
	m.queue(func() tea.Msg { return q.take(true) })
}

func (m *Model) sendPosts() {
	for {
		msg := m.posts.take(false)
		if len(msg.fns) == 0 {
			return
		}
		m.program.Send(msg)
	}
}

type postQueue struct {
	mu      sync.Mutex
	fns     []func()
	sending bool
}

func (q *postQueue) take(last bool) postMsg {
	q.mu.Lock()
	defer q.mu.Unlock()
	fns := q.fns
	q.fns = nil
	if last || len(fns) == 0 {
		q.sending = false
	}
	return postMsg{fns: fns}
}

func (m *Model) runTeaCommand(owner string, cmd tea.Cmd, done func(tea.Msg)) {
	if cmd == nil {
		return
	}
	m.queue(func() (out tea.Msg) {
		defer func() {
			if r := recover(); r != nil {
				out = asyncMsg{owner: owner, panic: r, stack: string(debug.Stack())}
			}
		}()
		msg := cmd()
		if done == nil {
			return nil
		}
		return commandMsg{owner: owner, done: done, msg: msg}
	})
}

func (m *Model) armIdleListeners() {
	if m.scheduler.idle == nil {
		m.scheduler.idle = map[int]bool{}
	}
	for i, l := range m.registry.IdleListeners() {
		if m.scheduler.idle[i] {
			continue
		}
		m.armIdle(i, l, l.Listener.Delay)
	}
}

func (m *Model) armIdle(index int, l plugin.OwnedIdle, wait time.Duration) {
	m.scheduler.idle[index] = true
	m.scheduler.after(m, shellOwner, wait, func() {
		elapsed := m.now().Sub(m.lastInput)
		if elapsed < l.Listener.Delay {
			m.armIdle(index, l, l.Listener.Delay-elapsed)
			return
		}
		m.scheduler.idle[index] = false
		m.registry.Guard(l.Owner, l.Listener.Run)
	})
}

func (m *Model) startBusy(owner, label string) (done func()) {
	m.busySeq++
	id := m.busySeq
	m.busy = append(m.busy, busyTask{id: id, owner: owner, label: label})
	m.ensureTicking()
	return func() {
		for i, b := range m.busy {
			if b.id == id {
				m.busy = append(m.busy[:i], m.busy[i+1:]...)
				return
			}
		}
	}
}
