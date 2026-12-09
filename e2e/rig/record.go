package rig

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"
)

type recorder struct {
	start      time.Time
	cols, rows int
	events     []castEvent

	partial []byte
}

type castEvent struct {
	at   time.Duration
	kind string
	data string
}

func (r *recorder) init(cols, rows int) {
	r.start = time.Now()
	r.cols, r.rows = cols, rows
}

func (r *recorder) add(kind, data string) {
	r.events = append(r.events, castEvent{at: time.Since(r.start), kind: kind, data: data})
}

func (r *recorder) output(p []byte) {
	data := append(r.partial, p...)
	cut := len(data)

	for back := 1; back <= 3 && back <= len(data); back++ {
		b := data[len(data)-back]
		if utf8.RuneStart(b) {
			if b >= 0x80 && !utf8.FullRune(data[len(data)-back:]) {
				cut = len(data) - back
			}
			break
		}
	}
	r.partial = append([]byte(nil), data[cut:]...)
	if cut > 0 {
		r.add("o", string(bytes.ToValidUTF8(data[:cut], []byte("�"))))
	}
}

func (r *recorder) input(data string) { r.add("i", data) }

func (r *recorder) resize(cols, rows int) { r.add("r", fmt.Sprintf("%dx%d", cols, rows)) }

func (r *recorder) cast(title string) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(map[string]any{
		"version":   2,
		"width":     r.cols,
		"height":    r.rows,
		"timestamp": r.start.Unix(),
		"title":     title,
		"env":       map[string]string{"TERM": "xterm-256color", "SHELL": "/bin/sh"},
	})
	for _, e := range r.events {
		_ = enc.Encode([]any{e.at.Seconds(), e.kind, e.data})
	}
	return b.Bytes()
}
