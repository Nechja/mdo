package app

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"

	"mdoffice/internal/ports"
)

type fileJob struct {
	path   string
	data   []byte
	render func() []byte
	remove bool
}

func (j fileJob) run(fsys ports.FS) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("write %s: %v", j.path, r)
		}
	}()
	if j.remove {
		if err := fsys.Remove(j.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	data := j.data
	if j.render != nil {
		data = j.render()
	}
	return fsys.WriteFile(j.path, data)
}

type writeQueue struct {
	fs      ports.FS
	mu      sync.Mutex
	idle    *sync.Cond
	pending []fileJob
	running bool
	failed  map[string]error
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
		err := job.run(q.fs)
		q.mu.Lock()
		if err != nil {
			if q.failed == nil {
				q.failed = map[string]error{}
			}
			q.failed[job.path] = err
		} else {
			delete(q.failed, job.path)
		}
		q.mu.Unlock()
	}
}

func (q *writeQueue) failure(paths ...string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, p := range paths {
		if err := q.failed[p]; err != nil {
			return err
		}
	}
	return nil
}

func (q *writeQueue) wait() {
	q.mu.Lock()
	defer q.mu.Unlock()
	for q.running {
		q.idle.Wait()
	}
}
