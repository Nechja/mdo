package app

import (
	"slices"
	"sync"

	"mdoffice/internal/ports"
)

type fileJob struct {
	path   string
	data   []byte
	remove bool
}

func (j fileJob) run(fsys ports.FS) {
	defer func() { recover() }()
	if j.remove {
		fsys.Remove(j.path)
		return
	}
	fsys.WriteFile(j.path, j.data)
}

type writeQueue struct {
	fs      ports.FS
	mu      sync.Mutex
	idle    *sync.Cond
	pending []fileJob
	running bool
}

func newWriteQueue(fsys ports.FS) *writeQueue {
	q := &writeQueue{fs: fsys}
	q.idle = sync.NewCond(&q.mu)
	return q
}

func (q *writeQueue) push(jobs ...fileJob) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, job := range jobs {
		if i := slices.IndexFunc(q.pending, func(p fileJob) bool { return p.path == job.path }); i >= 0 {
			q.pending[i] = job
			continue
		}
		q.pending = append(q.pending, job)
	}
	if !q.running && len(q.pending) > 0 {
		q.running = true
		go q.drain()
	}
}

func (q *writeQueue) drain() {
	for {
		q.mu.Lock()
		if len(q.pending) == 0 {
			q.running = false
			q.idle.Broadcast()
			q.mu.Unlock()
			return
		}
		job := q.pending[0]
		q.pending = q.pending[1:]
		q.mu.Unlock()
		job.run(q.fs)
	}
}

func (q *writeQueue) wait() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.running {
		q.idle.Wait()
	}
}
