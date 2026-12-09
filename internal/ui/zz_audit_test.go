package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	codeplugin "mdoffice/internal/plugins/code"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"mdoffice/cmd/mdo/builtin"
	"mdoffice/internal/adapters/clipboard"
	"mdoffice/internal/adapters/config"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/app"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

type auditDriver struct {
	tb   testing.TB
	m    *Model
	msgs chan tea.Msg
	root string
}

var cmdType = reflect.TypeOf(tea.Cmd(nil))

func (d *auditDriver) exec(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() { d.deliver(cmd()) }()
}

func (d *auditDriver) deliver(msg tea.Msg) {
	if msg == nil {
		return
	}
	if b, ok := msg.(tea.BatchMsg); ok {
		for _, c := range b {
			d.exec(c)
		}
		return
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Slice && v.Type().Elem() == cmdType {
		for i := 0; i < v.Len(); i++ {
			d.exec(v.Index(i).Interface().(tea.Cmd))
		}
		return
	}
	switch msg.(type) {
	case tea.QuitMsg:
		return
	}
	d.msgs <- msg
}

func (d *auditDriver) send(msg tea.Msg) {
	_, cmd := d.m.Update(msg)
	d.m.View()
	d.exec(cmd)
}

func (d *auditDriver) drain() int {
	n := 0
	for {
		select {
		case msg := <-d.msgs:
			d.send(msg)
			n++
		default:
			return n
		}
	}
}

func (d *auditDriver) settle(quiet, limit time.Duration) {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		select {
		case msg := <-d.msgs:
			d.send(msg)
		case <-time.After(quiet):
			return
		}
	}
}

func (d *auditDriver) key(r rune, text string) {
	d.send(tea.KeyPressMsg{Code: r, Text: text})
}

func (d *auditDriver) press(code rune, mod tea.KeyMod) {
	d.send(tea.KeyPressMsg{Code: code, Mod: mod})
}

func auditModel(tb testing.TB, root string, open []string, w, h int, plugins []plugin.Plugin) *auditDriver {
	state := tb.TempDir()
	store := config.New(config.Paths{ConfigDir: state, StateDir: state})
	cfg := settings.Default()
	fsys := osfs.New(root)
	var m *Model
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: root, StateDir: state, Settings: func() settings.Settings {
		if m == nil {
			return cfg
		}
		return m.settings
	}})
	var targets []OpenTarget
	for _, p := range open {
		targets = append(targets, OpenTarget{Path: filepath.Join(root, p)})
	}
	m = New(Options{
		Workspace: ws, Store: store, Settings: cfg, Themes: theme.NewRegistry(), Clipboard: clipboard.NewMemory(),
		FS: fsys, Plugins: plugins, StateDir: state, Version: "test", Open: targets, Getenv: func(string) string { return "" },
		Logf: func(string, ...any) {},
	})
	d := &auditDriver{tb: tb, m: m, msgs: make(chan tea.Msg, 4096), root: root}
	d.exec(m.Init())
	d.send(tea.WindowSizeMsg{Width: w, Height: h})
	return d
}

func fullDoc(lines int) string {
	var b strings.Builder
	for i := 1; i <= lines; i++ {
		switch {
		case i%100 == 1:
			fmt.Fprintf(&b, "## Section %05d\n", i)
		case i%1000 == 554, i%1000 == 556, i%500 == 251, i%500 == 255:
			b.WriteString("\n")
		case i%1000 == 555:
			b.WriteString("---\n")
		case i%500 == 252:
			fmt.Fprintf(&b, "| Item | Price | Total %05d |\n", i)
		case i%500 == 253:
			b.WriteString("|------|------:|------:|\n")
		case i%500 == 254:
			b.WriteString("| Tea | 4 | =B2*3 |\n")
		case i%10 == 0:
			fmt.Fprintf(&b, "- [ ] task %05d with a [[link]], a #tag and `code`\n", i)
		case i%7 == 0:
			fmt.Fprintf(&b, "Line %05d has a mispeled wrod in the **large** document.\n", i)
		default:
			fmt.Fprintf(&b, "Line %05d of the **large** document, with *some* markdown.\n", i)
		}
	}
	return b.String()
}

func writeAt(tb testing.TB, root, name, content string) {
	p := filepath.Join(root, name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		tb.Fatal(err)
	}
}

func timed(n int, fn func(i int)) []time.Duration {
	out := make([]time.Duration, n)
	for i := range out {
		began := time.Now()
		fn(i)
		out[i] = time.Since(began)
	}
	return out
}

func summary(s []time.Duration) string {
	c := slices.Clone(s)
	slices.Sort(c)
	var sum time.Duration
	for _, v := range c {
		sum += v
	}
	return fmt.Sprintf("mean %v p50 %v p95 %v max %v", (sum / time.Duration(len(c))).Round(time.Microsecond), c[len(c)/2].Round(time.Microsecond), c[len(c)*95/100].Round(time.Microsecond), c[len(c)-1].Round(time.Microsecond))
}

func allocsDuring(fn func()) (allocs uint64, bytes uint64) {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	fn()
	runtime.ReadMemStats(&b)
	return b.Mallocs - a.Mallocs, b.TotalAlloc - a.TotalAlloc
}

func decoratorTable(tb testing.TB, what string, n int, fn func()) {
	plugin.AuditDecorate = map[string]*plugin.AuditStat{}
	plugin.AuditLines = map[int]int{}
	fn()
	type row struct {
		owner string
		st    *plugin.AuditStat
	}
	var rows []row
	var total int64
	calls := 0
	for o, st := range plugin.AuditDecorate {
		rows = append(rows, row{o, st})
		total += st.Nanos
		calls += st.Calls
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].st.Nanos > rows[j].st.Nanos })
	lines := 0
	for _, c := range plugin.AuditLines {
		lines += c
	}
	auditf(tb, "%s: per op: %d Decorate(line) calls over %d distinct lines, decorator time %v", what, lines/n, len(plugin.AuditLines), (time.Duration(total) / time.Duration(n)).Round(time.Microsecond))
	for _, r := range rows {
		auditf(tb, "    %-12s %6d calls/op  %8v/op", r.owner, r.st.Calls/n, (time.Duration(r.st.Nanos) / time.Duration(n)).Round(100*time.Nanosecond))
	}
	plugin.AuditDecorate = nil
	plugin.AuditLines = nil
}

func auditf(tb testing.TB, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	tb.Log(line)
	if dir := os.Getenv("AUDIT_OUT"); dir != "" {
		f, _ := os.OpenFile(filepath.Join(dir, "inproc.txt"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		fmt.Fprintf(f, "%s: %s\n", tb.Name(), line)
		f.Close()
	}
}

func (d *auditDriver) gotoLine(line int) {
	d.send(tea.KeyPressMsg{Code: 'g', Mod: tea.ModCtrl})
	for _, r := range fmt.Sprint(line) {
		d.key(r, string(r))
	}
	d.press(tea.KeyEnter, 0)
}

func (d *auditDriver) measureEditing(tb testing.TB, label string) {
	const n = 300
	text := strings.Repeat("some wurds typed in the midle ", 10)[:n]
	var keys []time.Duration
	a, by := allocsDuring(func() {
		decoratorTable(tb, label+" keystroke", n, func() {
			keys = timed(n, func(i int) { d.key(rune(text[i]), text[i:i+1]) })
		})
	})
	auditf(tb, "%s keystroke Update+View: %s; %d allocs/op, %d KB/op", label, summary(keys), a/n, by/n/1024)
	var drains []time.Duration
	async := timed(20, func(int) {
		time.Sleep(20 * time.Millisecond)
		began := time.Now()
		d.drain()
		drains = append(drains, time.Since(began))
	})
	_ = async
	auditf(tb, "%s async completions drained on UI goroutine after typing: %s", label, summary(drains))
	d.settle(300*time.Millisecond, 10*time.Second)
	var moves []time.Duration
	a, by = allocsDuring(func() {
		decoratorTable(tb, label+" cursor left", n, func() {
			moves = timed(n, func(int) { d.press(tea.KeyLeft, 0) })
		})
	})
	auditf(tb, "%s cursor-left Update+View: %s; %d allocs/op, %d KB/op", label, summary(moves), a/n, by/n/1024)
	var downs []time.Duration
	decoratorTable(tb, label+" cursor down", 100, func() {
		downs = timed(100, func(int) { d.press(tea.KeyDown, 0) })
	})
	auditf(tb, "%s cursor-down Update+View: %s", label, summary(downs))
	var pages []time.Duration
	decoratorTable(tb, label+" page down", 30, func() {
		pages = timed(30, func(int) { d.press(tea.KeyPgDown, 0) })
	})
	auditf(tb, "%s page-down Update+View: %s", label, summary(pages))
	var enters []time.Duration
	enters = timed(30, func(int) { d.press(tea.KeyEnter, 0) })
	auditf(tb, "%s enter Update+View: %s", label, summary(enters))
	var views []time.Duration
	a, by = allocsDuring(func() {
		decoratorTable(tb, label+" idle frame", 100, func() {
			views = timed(100, func(int) { d.m.View() })
		})
	})
	auditf(tb, "%s View() alone (no change): %s; %d allocs/op, %d KB/op", label, summary(views), a/100, by/100/1024)
	var renders []time.Duration
	renders = timed(100, func(int) { d.m.render() })
	auditf(tb, "%s render() without String(): %s", label, summary(renders))
	frame := d.m.render()
	var strs []time.Duration
	strs = timed(100, func(int) { _ = frame.String() })
	auditf(tb, "%s Frame.String(): %s, %d bytes", label, summary(strs), len(frame.String()))
	var polls []time.Duration
	polls = timed(50, func(int) { d.m.Update(pollMsg{}); d.m.View() })
	auditf(tb, "%s pollMsg Update+View: %s", label, summary(polls))
}

func TestAuditInprocMarkdown(t *testing.T) {
	root := t.TempDir()
	writeAt(t, root, "doc.md", fullDoc(50000))
	began := time.Now()
	d := auditModel(t, root, []string{"doc.md"}, 200, 60, builtin.Plugins())
	auditf(t, "New+Init+first frame: %v", time.Since(began).Round(time.Millisecond))
	d.settle(500*time.Millisecond, 20*time.Second)
	auditf(t, "settled after %v", time.Since(began).Round(time.Millisecond))
	d.gotoLine(25003)
	d.settle(300*time.Millisecond, 10*time.Second)
	d.measureEditing(t, "md50k")
}

func TestAuditInprocMarkdownNoPlugins(t *testing.T) {
	root := t.TempDir()
	writeAt(t, root, "doc.md", fullDoc(50000))
	d := auditModel(t, root, []string{"doc.md"}, 200, 60, nil)
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(25003)
	d.settle(300*time.Millisecond, 10*time.Second)
	d.measureEditing(t, "md50k-noplugins")
}

func goSrc(lines int) string {
	var b strings.Builder
	b.WriteString("package big\n\nimport (\n\t\"fmt\"\n\t\"strings\"\n)\n\n")
	n := 7
	for i := 0; n < lines; i++ {
		fmt.Fprintf(&b, "type Thing%d struct {\n\tName  string\n\tCount int\n}\n\n", i)
		fmt.Fprintf(&b, "func (t *Thing%d) Describe(prefix string) string {\n", i)
		b.WriteString("\tvar parts []string\n\tfor i := 0; i < t.Count; i++ {\n\t\tif i%2 == 0 {\n\t\t\tparts = append(parts, fmt.Sprintf(\"%s-%d\", prefix, i))\n\t\t} else {\n\t\t\tparts = append(parts, strings.ToUpper(t.Name))\n\t\t}\n\t}\n\treturn strings.Join(parts, \",\")\n}\n\n")
		n += 18
	}
	return b.String()
}

func TestAuditInprocGo(t *testing.T) {
	root := t.TempDir()
	writeAt(t, root, "go.mod", "module big\n\ngo 1.22\n")
	writeAt(t, root, "big.go", goSrc(10000))
	os.Setenv("PATH", "/usr/bin:/bin")
	began := time.Now()
	d := auditModel(t, root, []string{"big.go"}, 200, 60, builtin.Plugins())
	auditf(t, "New+Init+first frame: %v", time.Since(began).Round(time.Millisecond))
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(5003)
	d.press(tea.KeyEnd, 0)
	d.press(tea.KeyEnter, 0)
	d.settle(300*time.Millisecond, 10*time.Second)
	d.measureEditing(t, "go10k")
}

func TestAuditInproc5MB(t *testing.T) {
	root := t.TempDir()
	var many strings.Builder
	for i := 0; many.Len() < 5<<20; i++ {
		fmt.Fprintf(&many, "Line %06d of a five megabyte note with a [[link]] and *emphasis* and words.\n", i)
	}
	writeAt(t, root, "many.md", many.String())
	writeAt(t, root, "one.md", strings.Repeat("word ", 1<<20)[:5<<20]+"\n")
	for _, name := range []string{"many.md", "one.md"} {
		t.Run(name, func(t *testing.T) {
			began := time.Now()
			d := auditModel(t, root, []string{name}, 200, 60, builtin.Plugins())
			auditf(t, "New+Init+first frame: %v", time.Since(began).Round(time.Millisecond))
			d.settle(500*time.Millisecond, 60*time.Second)
			auditf(t, "settled %v", time.Since(began).Round(time.Millisecond))
			if name == "many.md" {
				d.gotoLine(30000)
			}
			d.settle(300*time.Millisecond, 30*time.Second)
			d.measureEditing(t, "5mb-"+name)
		})
	}
}

func BenchmarkAuditKeystrokeMarkdown50k(b *testing.B) {
	root := b.TempDir()
	writeAt(b, root, "doc.md", fullDoc(50000))
	d := auditModel(b, root, []string{"doc.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(25003)
	d.settle(300*time.Millisecond, 10*time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.key('a', "a")
		d.drain()
	}
}

func BenchmarkAuditCursorMarkdown50k(b *testing.B) {
	root := b.TempDir()
	writeAt(b, root, "doc.md", fullDoc(50000))
	d := auditModel(b, root, []string{"doc.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(25003)
	d.settle(300*time.Millisecond, 10*time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			d.press(tea.KeyDown, 0)
		} else {
			d.press(tea.KeyRight, 0)
		}
		d.drain()
	}
}

func BenchmarkAuditKeystrokeGo10k(b *testing.B) {
	root := b.TempDir()
	writeAt(b, root, "go.mod", "module big\n\ngo 1.22\n")
	writeAt(b, root, "big.go", goSrc(10000))
	os.Setenv("PATH", "/usr/bin:/bin")
	d := auditModel(b, root, []string{"big.go"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(5003)
	d.press(tea.KeyEnd, 0)
	d.press(tea.KeyEnter, 0)
	d.settle(300*time.Millisecond, 10*time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.key('a', "a")
		d.drain()
	}
}

func BenchmarkAuditOneLine5MB(b *testing.B) {
	root := b.TempDir()
	writeAt(b, root, "one.md", strings.Repeat("word ", 1<<20)[:5<<20]+"\n")
	d := auditModel(b, root, []string{"one.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 60*time.Second)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		switch i % 3 {
		case 0:
			d.key('a', "a")
		case 1:
			d.press(tea.KeyDown, 0)
		case 2:
			d.press(tea.KeyUp, 0)
		}
	}
	b.StopTimer()
	d.settle(800*time.Millisecond, 60*time.Second)
}

func TestAuditRepoWalks(t *testing.T) {
	for _, src := range []string{os.Getenv("AUDIT_REPO"), os.Getenv("AUDIT_VAULT")} {
		t.Run(filepath.Base(src), func(t *testing.T) {
			began := time.Now()
			reg := theme.NewRegistry()
			auditf(t, "theme.NewRegistry: %v (%d themes)", time.Since(began).Round(time.Microsecond), len(reg.List()))
			began = time.Now()
			d := auditModel(t, src, []string{"README.md"}, 200, 60, builtin.Plugins())
			auditf(t, "New+Init+first frame: %v", time.Since(began).Round(time.Millisecond))
			d.settle(1500*time.Millisecond, 60*time.Second)
			auditf(t, "settled: %v", time.Since(began).Round(time.Millisecond))
			var ms runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&ms)
			auditf(t, "heap in use after settle: %d MB", ms.HeapInuse>>20)
			w := timed(5, func(int) { d.m.workspace.Files() })
			auditf(t, "workspace.Files() (sync walk used by prompt completions): %s, %d files", summary(w), len(d.m.workspace.Files()))
			r := timed(10, func(int) { d.m.runCommand("files.refresh") })
			auditf(t, "file tree refresh (collapsed, runs every 2s on UI goroutine): %s", summary(r))
			e := timed(1, func(int) { d.m.runCommand("files.expand-all") })
			auditf(t, "files.expand-all: %s", summary(e))
			r = timed(10, func(int) { d.m.runCommand("files.refresh") })
			auditf(t, "file tree refresh (all expanded, runs every 2s on UI goroutine): %s", summary(r))
			v := timed(20, func(int) { d.m.View() })
			auditf(t, "View() with expanded tree: %s", summary(v))
			p := timed(20, func(int) { d.m.Update(pollMsg{}); d.m.View() })
			auditf(t, "pollMsg Update+View with expanded tree: %s", summary(p))
		})
	}
}

func BenchmarkAuditFilesWalk(b *testing.B) {
	src := os.Getenv("AUDIT_REPO")
	state := b.TempDir()
	fsys := osfs.New(src)
	cfg := settings.Default()
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: src, StateDir: state, Settings: func() settings.Settings { return cfg }})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ws.Files()
	}
}

func BenchmarkAuditTreeList(b *testing.B) {
	src := os.Getenv("AUDIT_REPO")
	state := b.TempDir()
	fsys := osfs.New(src)
	cfg := settings.Default()
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: src, StateDir: state, Settings: func() settings.Settings { return cfg }})
	dirs := []string{}
	for p := 0; p < 50; p++ {
		for s := 0; s < 20; s++ {
			dirs = append(dirs, filepath.Join(src, fmt.Sprintf("pkg%02d/sub%02d", p, s)))
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, d := range dirs {
			ws.List(d)
		}
	}
}

func TestAuditVaultHeap(t *testing.T) {
	src := os.Getenv("AUDIT_VAULT")
	d := auditModel(t, src, []string{"Home.md"}, 200, 60, builtin.Plugins())
	d.settle(1500*time.Millisecond, 8*time.Second)
	for i := 0; i < 3; i++ {
		runtime.GC()
	}
	f, _ := os.Create(filepath.Join(os.Getenv("AUDIT_OUT"), "vault.heap"))
	pprofWriteHeap(f)
	f.Close()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	auditf(t, "vault heap in use %d MB, sys %d MB", ms.HeapInuse>>20, ms.Sys>>20)
	_ = d
}

func TestAuditInprocBlocks(t *testing.T) {
	root := t.TempDir()
	src := strings.Split(fullDoc(50000), "\n")
	var b strings.Builder
	for i, l := range src {
		b.WriteString(l)
		b.WriteByte('\n')
		if i%400 == 399 {
			b.WriteString("\n![pic](pic.png)\n\n```mermaid\nflowchart TD\n  A[Start] --> B[Middle]\n  B --> C[End]\n```\n\n")
		}
	}
	writeAt(t, root, "doc.md", b.String())
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 64; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 4), uint8(y * 8), 128, 255})
		}
	}
	var pngBuf bytes.Buffer
	png.Encode(&pngBuf, img)
	writeAt(t, root, "pic.png", pngBuf.String())
	d := auditModel(t, root, []string{"doc.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 20*time.Second)
	d.gotoLine(25003)
	d.settle(500*time.Millisecond, 10*time.Second)
	d.measureEditing(t, "md50k+blocks")
	var wheel []time.Duration
	decoratorTable(t, "md50k+blocks wheel", 50, func() {
		wheel = timed(50, func(int) { d.send(tea.MouseWheelMsg{X: 100, Y: 30, Button: tea.MouseWheelDown}) })
	})
	auditf(t, "md50k+blocks wheel: %s", summary(wheel))
	var jump []time.Duration
	decoratorTable(t, "md50k+blocks ctrl+end/ctrl+home", 10, func() {
		jump = timed(10, func(i int) {
			if i%2 == 0 {
				d.press(tea.KeyEnd, tea.ModCtrl)
			} else {
				d.press(tea.KeyHome, tea.ModCtrl)
			}
		})
	})
	auditf(t, "md50k+blocks ctrl+end/home: %s", summary(jump))
}

func heapMB() uint64 {
	runtime.GC()
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	return ms.HeapInuse >> 20
}

func TestAuditMemoryGrowth(t *testing.T) {
	src := os.Getenv("AUDIT_VAULT")
	state := t.TempDir()
	fsys := osfs.New(src)
	cfg := settings.Default()
	ws := app.NewWorkspace(app.Options{FS: fsys, Root: src, StateDir: state, Settings: func() settings.Settings { return cfg }})
	h0 := heapMB()
	began := time.Now()
	ws.ScanVault(context.Background())
	auditf(t, "ScanVault 5k notes: %v, heap +%d MB", time.Since(began).Round(time.Millisecond), heapMB()-h0)

	root := t.TempDir()
	doc := fullDoc(50000)
	writeAt(t, root, "doc.md", doc)
	d := auditModel(t, root, []string{"doc.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 20*time.Second)
	base := heapMB()
	auditf(t, "md50k open, heap %d MB", base)
	for i := 0; i < 50000/58+2; i++ {
		d.press(tea.KeyPgDown, 0)
	}
	d.settle(800*time.Millisecond, 20*time.Second)
	auditf(t, "after paging through whole doc: heap %d MB (+%d)", heapMB(), heapMB()-base)
	base = heapMB()
	for i := 0; i < 2000; i++ {
		d.key('x', "x")
		d.press(tea.KeyLeft, 0)
		d.drain()
	}
	d.settle(800*time.Millisecond, 20*time.Second)
	auditf(t, "after 2000 non-merging edits: heap %d MB (+%d)", heapMB(), heapMB()-base)
	base = heapMB()
	for i := 0; i < 10; i++ {
		d.send(tea.KeyPressMsg{Code: 'a', Mod: tea.ModCtrl})
		d.send(tea.PasteMsg{Content: doc})
		d.drain()
	}
	d.settle(800*time.Millisecond, 30*time.Second)
	auditf(t, "after 10 select-all+paste of the 3.4 MB doc: heap %d MB (+%d)", heapMB(), heapMB()-base)
}

func callbackTable(tb testing.TB, what string, fn func()) {
	AuditCallbacks = map[string]*AuditCall{}
	fn()
	type row struct {
		k string
		c *AuditCall
	}
	var rows []row
	for k, c := range AuditCallbacks {
		rows = append(rows, row{k, c})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].c.Total > rows[j].c.Total })
	for i, r := range rows {
		if i >= 12 {
			break
		}
		auditf(tb, "%s UI-goroutine callback %-22s n=%-4d total %-10v mean %-10v max %v", what, r.k, r.c.N, r.c.Total.Round(time.Microsecond), (r.c.Total / time.Duration(r.c.N)).Round(time.Microsecond), r.c.Max.Round(time.Microsecond))
	}
	AuditCallbacks = nil
}

func TestAuditCallbacks(t *testing.T) {
	cases := []struct{ name, file, content string; line int }{
		{"md50k", "doc.md", fullDoc(50000), 25003},
		{"go10k", "big.go", goSrc(10000), 5003},
	}
	os.Setenv("PATH", "/usr/bin:/bin")
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeAt(t, root, c.file, c.content)
			writeAt(t, root, "go.mod", "module big\n")
			d := auditModel(t, root, []string{c.file}, 200, 60, builtin.Plugins())
			d.settle(500*time.Millisecond, 20*time.Second)
			d.gotoLine(c.line)
			d.settle(500*time.Millisecond, 20*time.Second)
			callbackTable(t, c.name, func() {
				text := "typing a sentence with some wurds "
				for round := 0; round < 5; round++ {
					for i := range text {
						d.key(rune(text[i]), text[i:i+1])
						time.Sleep(60 * time.Millisecond)
						d.drain()
					}
					d.settle(1200*time.Millisecond, 20*time.Second)
				}
			})
		})
	}
}

func TestAuditMessagesPerKeystroke(t *testing.T) {
	os.Setenv("PATH", "/usr/bin:/bin")
	cases := []struct {
		name, file, content string
		line                int
	}{
		{"md50k", "doc.md", fullDoc(50000), 25003},
		{"go10k", "big.go", goSrc(10000), 5003},
		{"small-md", "note.md", fullDoc(200), 100},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeAt(t, root, c.file, c.content)
			writeAt(t, root, "go.mod", "module big\n")
			d := auditModel(t, root, []string{c.file}, 200, 60, builtin.Plugins())
			d.settle(500*time.Millisecond, 20*time.Second)
			d.gotoLine(c.line)
			d.settle(500*time.Millisecond, 20*time.Second)
			const keys = 100
			text := strings.Repeat("typing a sentence with some wurds ", 4)[:keys]
			var keyTime, otherTime time.Duration
			others := map[string]int{}
			otherN := 0
			for i := 0; i < keys; i++ {
				began := time.Now()
				d.key(rune(text[i]), text[i:i+1])
				keyTime += time.Since(began)
				deadline := time.Now().Add(100 * time.Millisecond)
				for time.Now().Before(deadline) {
					select {
					case msg := <-d.msgs:
						b := time.Now()
						d.send(msg)
						otherTime += time.Since(b)
						otherN++
						others[fmt.Sprintf("%T", msg)]++
					case <-time.After(time.Until(deadline)):
					}
				}
			}
			auditf(t, "%s at 10 keys/s: key Update+View %v/key; %.1f follow-up msgs/key costing %v/key on the UI goroutine; types %v",
				c.name, (keyTime / keys).Round(time.Microsecond), float64(otherN)/keys, (otherTime / keys).Round(time.Microsecond), others)
			began := time.Now()
			n := 0
			for time.Since(began) < 5*time.Second {
				select {
				case msg := <-d.msgs:
					d.send(msg)
					n++
				case <-time.After(100 * time.Millisecond):
				}
			}
			auditf(t, "%s idle: %d msgs in 5s", c.name, n)
		})
	}
}

func (d *auditDriver) label(msg tea.Msg) string {
	switch m := msg.(type) {
	case timerMsg:
		if t, ok := d.m.scheduler.timers[m.id]; ok {
			return "timer:" + t.owner
		}
		return "timer:cancelled"
	case asyncMsg:
		return "async:" + m.owner
	}
	return fmt.Sprintf("%T", msg)
}

func TestAuditIdleMessages(t *testing.T) {
	os.Setenv("PATH", "/usr/bin:/bin")
	for _, c := range []struct{ name, file, content string }{{"go10k", "big.go", goSrc(10000)}, {"md50k", "doc.md", fullDoc(50000)}} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			writeAt(t, root, c.file, c.content)
			writeAt(t, root, "go.mod", "module big\n")
			d := auditModel(t, root, []string{c.file}, 200, 60, builtin.Plugins())
			d.settle(500*time.Millisecond, 5*time.Second)
			d.gotoLine(5003)
			for i := 0; i < 20; i++ {
				d.key('x', "x")
				time.Sleep(50 * time.Millisecond)
				d.drain()
			}
			for _, phase := range []string{"0-5s after typing", "5-15s after typing", "15-35s after typing"} {
				dur := map[string]time.Duration{"0-5s after typing": 5 * time.Second, "5-15s after typing": 10 * time.Second, "15-35s after typing": 20 * time.Second}[phase]
				counts := map[string]int{}
				var cost time.Duration
				began := time.Now()
				n := 0
				for time.Since(began) < dur {
					select {
					case msg := <-d.msgs:
						counts[d.label(msg)]++
						b := time.Now()
						d.send(msg)
						cost += time.Since(b)
						n++
					case <-time.After(50 * time.Millisecond):
					}
				}
				auditf(t, "%s %s: %.1f msgs/s, UI busy %.2f%%, by source %v", c.name, phase, float64(n)/dur.Seconds(), float64(cost)/float64(dur)*100, counts)
			}
		})
	}
}

func TestAuditCodeLoop(t *testing.T) {
	os.Setenv("PATH", "/usr/bin:/bin")
	root := t.TempDir()
	writeAt(t, root, "big.go", goSrc(10000))
	writeAt(t, root, "go.mod", "module big\n")
	d := auditModel(t, root, []string{"big.go"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 5*time.Second)
	d.gotoLine(5003)
	for i := 0; i < 20; i++ {
		d.key('x', "x")
		time.Sleep(50 * time.Millisecond)
		d.drain()
	}
	clear(codeplugin.AuditCounts)
	began := time.Now()
	for time.Since(began) < 5*time.Second {
		select {
		case msg := <-d.msgs:
			d.send(msg)
		case <-time.After(50 * time.Millisecond):
		}
	}
	doc := d.m.activeDoc()
	auditf(t, "5s idle code counters: %v; buffer version %d", codeplugin.AuditCounts, doc.Buffer().Version())
}

func TestAuditOneLineCallbacks(t *testing.T) {
	root := t.TempDir()
	writeAt(t, root, "one.md", strings.Repeat("word ", 1<<20)[:5<<20]+"\n")
	d := auditModel(t, root, []string{"one.md"}, 200, 60, builtin.Plugins())
	d.settle(500*time.Millisecond, 30*time.Second)
	callbackTable(t, "one.md", func() {
		for i := 0; i < 10; i++ {
			d.key('a', "a")
			time.Sleep(100 * time.Millisecond)
			d.drain()
		}
		d.settle(1500*time.Millisecond, 30*time.Second)
	})
}
