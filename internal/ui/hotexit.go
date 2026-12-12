package ui

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/icons"
)

const hotExitDelay = 1200 * time.Millisecond

type backgroundWriter struct {
	mu      sync.Mutex
	idle    *sync.Cond
	pending func()
	running bool
	onPanic func(any)
}

func (w *backgroundWriter) push(job func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.idle == nil {
		w.idle = sync.NewCond(&w.mu)
	}
	w.pending = job
	if !w.running {
		w.running = true
		go w.drain()
	}
}

func (w *backgroundWriter) drain() {
	for {
		w.mu.Lock()
		job := w.pending
		w.pending = nil
		if job == nil {
			w.running = false
			w.idle.Broadcast()
			w.mu.Unlock()
			return
		}
		w.mu.Unlock()
		func() {
			defer func() {
				if r := recover(); r != nil && w.onPanic != nil {
					w.onPanic(r)
				}
			}()
			job()
		}()
	}
}

func (w *backgroundWriter) wait() {
	w.mu.Lock()
	defer w.mu.Unlock()
	for w.running {
		w.idle.Wait()
	}
}

func (m *Model) scheduleHotExit() {
	if m.hotExitArmed {
		return
	}
	m.hotExitArmed = true
	m.scheduler.after(m, shellOwner, hotExitDelay, m.hotExitTick)
}

func (m *Model) hotExitTick() {
	m.hotExitArmed = false
	if quiet := m.now().Sub(m.lastEdit); quiet < hotExitDelay {
		m.hotExitArmed = true
		m.scheduler.after(m, shellOwner, hotExitDelay-quiet, m.hotExitTick)
		return
	}
	m.workspace.SnapshotRecovery()
	if err := m.workspace.RecoveryError(); err != nil && !m.recoveryWarned {
		m.recoveryWarned = true
		m.setStatus("Unsaved changes cannot be backed up: " + err.Error())
	} else if err == nil {
		m.recoveryWarned = false
	}
	m.saveSessionSoon()
}

func (m *Model) sessionKey() string {
	if m.opts.SessionKey != "" {
		return m.opts.SessionKey
	}
	return m.workspace.Root()
}

func (m *Model) sessionSignature() string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(m.active))
	for _, t := range m.tabs {
		b.WriteByte('\x00')
		if !t.welcome {
			b.WriteString(t.doc.Path())
		}
	}
	return b.String()
}

func (m *Model) saveSessionOnTabChange() {
	if m.startingUp || m.quitting {
		return
	}
	if signature := m.sessionSignature(); signature != m.sessionSaved {
		m.sessionSaved = signature
		m.saveSessionSoon()
	}
}

func (m *Model) rememberSession(final bool) settings.Session {
	var tabs []app.TabSnapshot
	active := 0
	for i, t := range m.tabs {
		if t.welcome || t.doc.Untitled() {
			continue
		}
		if i == m.active {
			active = len(tabs)
		}
		cur := t.doc.Buffer().Cursor()
		tabs = append(tabs, app.TabSnapshot{Path: t.doc.Path(), Line: cur.Line, Column: cur.Col, ScrollTop: t.ed.ScrollTop(), Folded: t.ed.Folded()})
	}
	next := app.SessionWithVaultKey(m.session, m.sessionKey(), m.workspace.Root(), tabs, active)
	if !final {
		next.RecentFiles, next.RecentVaults = m.session.RecentFiles, m.session.RecentVaults
	}
	m.session = next
	m.session.LastTheme = m.theme.ID
	return m.session
}

func (m *Model) writeSession(mine settings.Session, key string) {
	m.updateSessionFile(func(disk settings.Session) settings.Session { return app.MergeSession(disk, mine, key) })
}

func (m *Model) updateSessionFile(merge func(disk settings.Session) settings.Session) {
	var err error
	if locking, ok := m.opts.Store.(interface {
		UpdateSession(func(settings.Session) settings.Session) error
	}); ok {
		err = locking.UpdateSession(merge)
	} else {
		disk, _ := m.opts.Store.LoadSession()
		err = m.opts.Store.SaveSession(merge(disk))
	}
	if err != nil {
		m.opts.Logf("save session: %v", err)
	}
}

func (m *Model) saveSessionSoon() {
	mine, key := m.rememberSession(false), m.sessionKey()
	m.sessionWriter.push(func() { m.writeSession(mine, key) })
}

func (m *Model) saveSession() {
	mine := m.rememberSession(true)
	m.sessionWriter.wait()
	m.writeSession(mine, m.sessionKey())
}

const quitHookDeadline = 2 * time.Second

func (m *Model) finishQuit() {
	m.workspace.DiscardAllRecovery()
	m.wrapUp()
}

func (m *Model) wrapUp() {
	m.saveSession()
	hooks := m.registry.QuitHooks()
	if len(hooks) == 0 || m.quitWaiting > 0 {
		m.quitting = m.quitting || len(hooks) == 0
		return
	}
	m.quitWaiting = len(hooks)
	m.status = statusMessage{text: "Finishing up" + m.icons.Glyph(icons.Ellipsis), expires: m.now().Add(quitHookDeadline + time.Second)}
	m.scheduler.after(m, shellOwner, quitHookDeadline, func() { m.quitting = true })
	for _, h := range hooks {
		finished := false
		done := func() {
			if finished {
				return
			}
			finished = true
			m.post(func() {
				m.quitWaiting--
				if m.quitWaiting <= 0 {
					m.quitting = true
				}
			})
		}
		if !m.registry.Guard(h.Owner, func() { h.Hook(done) }) {
			done()
		}
	}
}
