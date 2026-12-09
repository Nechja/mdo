package links

import (
	"strings"
	"sync"
	"testing"

	"mdoffice/internal/adapters/memfs"
	"mdoffice/internal/core/vault"
)

func linksOf(v *vault.Vault, p string) string {
	var out []string
	for _, l := range v.Outgoing(p) {
		out = append(out, l.Link.Target)
	}
	return strings.Join(out, ",")
}

func TestQueuedUnsavedTextNeverOverwritesTheSavedIndex(t *testing.T) {
	files := memfs.FromMap(map[string]string{"a.md": "[[old]]", "old.md": "", "saved.md": ""})
	v := vault.New(files, "")
	v.Update("a.md", "[[old]]")
	job := indexJob{path: "a.md", text: "[[typing]]", stamp: v.Stamp("a.md")}
	v.Update("a.md", "[[saved]]")
	indexBatch(v, files, []indexJob{job})
	if got := linksOf(v, "a.md"); got != "saved" {
		t.Fatalf("index links to %q after a stale background update; want the saved text", got)
	}
}

func TestLaterQueuedTextStillLandsAfterThePluginsOwnWrites(t *testing.T) {
	files := memfs.FromMap(map[string]string{"a.md": ""})
	v := vault.New(files, "")
	v.Update("a.md", "")
	first := indexJob{path: "a.md", text: "[[one]]", stamp: v.Stamp("a.md")}
	second := indexJob{path: "a.md", text: "[[two]]", stamp: v.Stamp("a.md")}
	written := indexBatch(v, files, []indexJob{first})
	written.rebase(&second)
	third := indexJob{path: "a.md", text: "[[three]]", stamp: v.Stamp("a.md")}
	written = indexBatch(v, files, []indexJob{second})
	if got := linksOf(v, "a.md"); got != "two" {
		t.Fatalf("a newer edit queued during the previous batch was dropped; links %q", got)
	}
	written.rebase(&third)
	indexBatch(v, files, []indexJob{third})
	if got := linksOf(v, "a.md"); got != "three" {
		t.Fatalf("an edit queued between the plugin's own writes was dropped; links %q", got)
	}
}

func TestStaleClosedNoteIsNotRemovedAfterASave(t *testing.T) {
	files := memfs.FromMap(map[string]string{"x.md": ""})
	v := vault.New(files, "")
	job := indexJob{path: "gone.md", fromDisk: true, stamp: v.Stamp("gone.md")}
	v.Update("gone.md", "[[x]]")
	indexBatch(v, files, []indexJob{job})
	if _, ok := v.Note("gone.md"); !ok {
		t.Fatal("a stale close job removed a note that was indexed after it was queued")
	}
}

func TestStampedUpdatesRaceSafelyWithSaves(t *testing.T) {
	files := memfs.FromMap(map[string]string{"a.md": ""})
	v := vault.New(files, "")
	v.Update("a.md", "")
	var wg sync.WaitGroup
	for i := range 50 {
		job := indexJob{path: "a.md", text: "[[stale]]", stamp: v.Stamp("a.md")}
		wg.Add(1)
		go func() {
			defer wg.Done()
			indexBatch(v, files, []indexJob{job})
		}()
		if i%2 == 0 {
			v.Update("a.md", "[[saved]]")
		}
	}
	wg.Wait()
	v.Update("a.md", "[[final]]")
	stale := indexJob{path: "a.md", text: "[[stale]]", stamp: v.Stamp("a.md") - 1}
	indexBatch(v, files, []indexJob{stale})
	if got := linksOf(v, "a.md"); got != "final" {
		t.Fatalf("links %q; want the last save", got)
	}
}
