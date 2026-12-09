package daily_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const binary = "./cmd/mdo"

func start(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Cmd = binary
	return harness.Start(t, l)
}

func statusLine(s *rig.Screen) string {
	_, rows := s.Size()
	return s.Line(rows - 1)
}

func waitStatus(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("status bar shows "+text, func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), text)
	})
}

func palette(tm *rig.Term, title string) {
	tm.Press("f1")
	tm.WaitFor("─ Command Palette ─")
	tm.Type(title)
	tm.WaitFor(title)
	tm.Press("enter")
	tm.WaitGone("─ Command Palette ─")
}

var topics = []string{"garden", "budget", "rust", "kubernetes", "reading", "travel", "health", "recipes", "work", "ideas"}

func realVault(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	r := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		topic := topics[i%len(topics)]
		folder := filepath.Join(dir, topic)
		if i%3 == 0 {
			folder = filepath.Join(folder, "archive", fmt.Sprintf("%d", 2020+i%5))
		}
		var b strings.Builder
		fmt.Fprintf(&b, "---\ntitle: %s note %d\ntags: [%s, note]\ncreated: 2025-%02d-%02d\n---\n\n", topic, i, topic, 1+i%12, 1+i%28)
		fmt.Fprintf(&b, "# %s note %d\n\n", strings.ToUpper(topic[:1])+topic[1:], i)
		for p := 0; p < 3+r.Intn(5); p++ {
			fmt.Fprintf(&b, "Paragraph %d about %s with a link to [[%s note %d]] and #%s.\n\n", p, topic, topics[(i+1)%len(topics)], (i+1)%200, topic)
		}
		b.WriteString("- [ ] follow up\n- [x] done thing\n\n![diagram](../assets/diagram.png)\n")
		harness.WriteFile(t, filepath.Join(folder, fmt.Sprintf("%s note %d.md", topic, i)), b.String())
	}
	harness.WriteFile(t, filepath.Join(dir, "assets", "diagram.png"), "\x89PNG\r\n\x1a\n")
	harness.WriteFile(t, filepath.Join(dir, ".obsidian", "app.json"), "{}\n")
	harness.WriteFile(t, filepath.Join(dir, "README.md"), readme)
	harness.WriteFile(t, filepath.Join(dir, "windows.md"), strings.ReplaceAll("# From Windows\n\nLine one\nLine two\n", "\n", "\r\n"))
	var log strings.Builder
	for log.Len() < 5<<20 {
		fmt.Fprintf(&log, "2025-11-%02d 12:%02d:%02d INFO request id=%08x path=/api/v1/items status=200 took=%dms\n", 1+log.Len()%28, log.Len()%60, log.Len()%60, log.Len(), log.Len()%300)
	}
	harness.WriteFile(t, filepath.Join(dir, "logs", "server log.md"), log.String())
	return dir
}

const readme = `<p align="center"><img src="logo.svg" width="120"></p>

# Project 🚀

[![Build](https://img.shields.io/badge/build-passing-green.svg)](https://ci.example.com) [![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

> **Note**
> This is a :sparkles: GitHub README.

| Feature | Status |
|---------|:------:|
| Fast    | ✅     |
| Small   | ❌     |

` + "```go\nfunc main() {\n\tfmt.Println(\"hi\")\n}\n```\n" + `
<details><summary>More</summary>

Hidden text.

</details>
`

func pidOf(t testing.TB, tm *rig.Term) int {
	t.Helper()
	exe := rig.Build(t, binary)
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		target, err := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		if err != nil || target != exe {
			continue
		}
		if cwd, _ := os.Readlink(filepath.Join("/proc", e.Name(), "cwd")); cwd == tm.Dir() {
			return pid
		}
	}
	t.Fatalf("no mdo process runs in %s", tm.Dir())
	return 0
}

func cpuTicks(t testing.TB, pid int) int {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+2:]))
	user, _ := strconv.Atoi(fields[11])
	system, _ := strconv.Atoi(fields[12])
	return user + system
}

func waitFile(t testing.TB, tm *rig.Term, path string, ok func(string) bool) {
	t.Helper()
	tm.WaitForFunc("the file "+filepath.Base(path)+" on disk", func(*rig.Screen) bool {
		data, err := os.ReadFile(path)
		return err == nil && ok(string(data))
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
