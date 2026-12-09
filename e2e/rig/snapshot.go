package rig

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	cellW    = 9
	cellH    = 18
	fontSize = 15
)

var (
	artifactMu       sync.Mutex
	artifactCounters = map[string]int{}
)

func artifactsRoot() (string, error) {
	if dir := os.Getenv(envArtifacts); dir != "" {
		return filepath.Abs(dir)
	}
	root, err := moduleRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "e2e", "artifacts"), nil
}

func sanitizeName(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.', r == '=', r == '+':
			return r
		}
		return '_'
	}, name)
}

func sanitizePath(name string) string {
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = sanitizeName(p)
		if parts[i] == "" || parts[i] == "." || parts[i] == ".." {
			parts[i] = "_"
		}
	}
	return filepath.Join(parts...)
}

func (tm *Term) ArtifactDir() string {
	root, err := artifactsRoot()
	if err != nil {
		tm.t.Helper()
		tm.failf("%v", err)
	}
	return filepath.Join(root, sanitizePath(tm.t.Name()))
}

func (tm *Term) artifactPath(name, ext string, numbered bool) (string, error) {
	dir := tm.ArtifactDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file := sanitizeName(name) + ext
	if numbered {
		artifactMu.Lock()
		key := dir + "\x00" + name
		n, ok := artifactCounters[key]
		if !ok {

			artifactCounters[dir]++
			n = artifactCounters[dir]
			artifactCounters[key] = n
		}
		artifactMu.Unlock()
		file = fmt.Sprintf("%02d-%s", n, file)
	}
	return filepath.Join(dir, file), nil
}

func (tm *Term) SnapshotText(name string) string {
	tm.t.Helper()
	if !snapshotsEnabled() {
		return ""
	}
	return tm.writeArtifact(name, ".txt", true, []byte(tm.Screen().Dump()+"\n"))
}

func (tm *Term) SnapshotHTML(name string) string {
	tm.t.Helper()
	if !snapshotsEnabled() {
		return ""
	}
	scr := tm.Screen()
	return tm.writeArtifact(name, ".html", true, []byte(scr.HTML(tm.t.Name()+" — "+name)))
}

func (tm *Term) SnapshotPNG(name string) string {
	tm.t.Helper()
	if !snapshotsEnabled() {
		return ""
	}
	chrome := findChrome()
	if chrome == "" {
		tm.t.Logf("rig: SnapshotPNG(%q) skipped: no Chrome found (set %s to its path)", name, envChrome)
		return ""
	}
	scr := tm.Screen()
	htmlPath := tm.writeArtifact(name, ".html", true, []byte(scr.HTML(tm.t.Name()+" — "+name)))
	pngPath, err := tm.artifactPath(name, ".png", true)
	if err != nil {
		tm.failf("SnapshotPNG(%q): %v", name, err)
	}
	if err := renderPNG(chrome, htmlPath, pngPath, scr.cols*cellW, scr.rows*cellH); err != nil {
		tm.t.Logf("rig: SnapshotPNG(%q) skipped: %v", name, err)
		return ""
	}
	tm.t.Logf("rig: snapshot %s", pngPath)
	return pngPath
}

func (tm *Term) writeArtifact(name, ext string, numbered bool, data []byte) string {
	tm.t.Helper()
	path, err := tm.artifactPath(name, ext, numbered)
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		tm.t.Logf("rig: cannot write artifact %s%s: %v", name, ext, err)
		return ""
	}
	return path
}

func (tm *Term) saveArtifacts(failed bool) {
	tm.t.Helper()
	name := "final"
	if failed {
		name = "failure"
	}
	scr := tm.Screen()
	txt := tm.writeArtifact(name, ".txt", false, []byte(scr.Dump()+"\n"))
	tm.writeArtifact(name, ".html", false, []byte(scr.HTML(tm.t.Name()+" — "+name)))
	tm.s.mu.Lock()
	cast := tm.s.rec.cast(tm.t.Name())
	tm.s.mu.Unlock()
	tm.writeArtifact("session", ".cast", false, cast)
	if failed && txt != "" {
		tm.t.Logf("rig: failure artifacts (screen as text and HTML, session.cast for asciinema) in %s", filepath.Dir(txt))
	}
}

func findChrome() string {
	if p := os.Getenv(envChrome); p != "" {
		if _, err := exec.LookPath(p); err == nil {
			return p
		}
		return ""
	}
	for _, name := range []string{"/usr/bin/google-chrome", "google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

func renderPNG(chrome, htmlPath, pngPath string, width, height int) error {

	profile, err := os.MkdirTemp("", "mdo-e2e-chrome-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile) //nolint:errcheck

	scale := 1.0
	if v, err := strconv.ParseFloat(os.Getenv(envScale), 64); err == nil && v > 0 {
		scale = v
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome,
		"--headless=new",
		"--screenshot="+pngPath,
		fmt.Sprintf("--window-size=%d,%d", width, height),
		fmt.Sprintf("--force-device-scale-factor=%g", scale),
		"--hide-scrollbars",
		"--disable-gpu",
		"--no-first-run",
		"--no-default-browser-check",
		"--user-data-dir="+profile,
		"file://"+htmlPath,
	)
	if os.Getuid() == 0 {

		cmd.Args = append(cmd.Args[:1], append([]string{"--no-sandbox"}, cmd.Args[1:]...)...)
	}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %v\n%s", chrome, err, out.String())
	}
	if _, err := os.Stat(pngPath); err != nil {
		return fmt.Errorf("%s wrote no screenshot\n%s", chrome, out.String())
	}
	return nil
}

type htmlStyle struct {
	fg, bg     Color
	bold       bool
	italic     bool
	underline  UnderlineStyle
	ulColor    Color
	strike     bool
	cursorMark CursorShape
	cursor     bool
	wide       bool
}

func blend(a, b Color) Color {
	return RGB(uint8((int(a.R)+int(b.R))/2), uint8((int(a.G)+int(b.G))/2), uint8((int(a.B)+int(b.B))/2))
}

func (s *Screen) htmlStyleOf(x, y int) htmlStyle {
	c := s.Cell(x, y)
	fg, bg := c.Fg, c.Bg
	if fg.Default {
		fg = s.DefaultFg
	}
	if bg.Default {
		bg = s.DefaultBg
	}
	if c.Reverse {
		fg, bg = bg, fg
	}
	if c.Faint {
		fg = blend(fg, bg)
	}
	if c.Conceal {
		fg = bg
	}
	st := htmlStyle{
		fg: fg, bg: bg,
		bold: c.Bold, italic: c.Italic, strike: c.Strike,
		underline: c.Underline, ulColor: c.UnderlineColor,
		wide: c.Width > 1,
	}
	if s.CursorVisible && s.Cursor == (Pos{X: x, Y: y}) {
		st.cursor = true
		st.cursorMark = s.CursorShape
		if s.CursorShape == CursorBlock {
			st.fg, st.bg = st.bg, st.fg
		}
	}
	return st
}

func (st htmlStyle) css() string {
	var b strings.Builder
	fmt.Fprintf(&b, "color:%s;background:%s;", st.fg, st.bg)
	if st.wide {
		fmt.Fprintf(&b, "width:%dpx;text-align:center;", 2*cellW)
	}
	if st.bold {
		b.WriteString("font-weight:bold;")
	}
	if st.italic {
		b.WriteString("font-style:italic;")
	}
	var lines []string
	if st.underline != UnderlineNone {
		lines = append(lines, "underline")
	}
	if st.strike {
		lines = append(lines, "line-through")
	}
	if len(lines) > 0 {
		fmt.Fprintf(&b, "text-decoration-line:%s;", strings.Join(lines, " "))
		switch st.underline {
		case UnderlineDouble:
			b.WriteString("text-decoration-style:double;")
		case UnderlineCurly:
			b.WriteString("text-decoration-style:wavy;")
		case UnderlineDotted:
			b.WriteString("text-decoration-style:dotted;")
		case UnderlineDashed:
			b.WriteString("text-decoration-style:dashed;")
		}
		if st.underline != UnderlineNone && !st.ulColor.Default {
			fmt.Fprintf(&b, "text-decoration-color:%s;", st.ulColor)
		}
	}
	if st.cursor {

		switch st.cursorMark {
		case CursorBar:
			fmt.Fprintf(&b, "box-shadow:inset 2px 0 0 %s;", st.fg)
		case CursorUnderline:
			fmt.Fprintf(&b, "box-shadow:inset 0 -2px 0 %s;", st.fg)
		}
	}
	return b.String()
}

func (s *Screen) HTML(title string) string {
	classes := map[htmlStyle]int{}
	var styles []htmlStyle
	var body strings.Builder
	for y := 0; y < s.rows; y++ {
		body.WriteString(`<div class="r">`)
		for x := 0; x < s.cols; x++ {
			c := s.Cell(x, y)
			if c.Width == 0 {
				continue
			}
			st := s.htmlStyleOf(x, y)
			id, ok := classes[st]
			if !ok {
				id = len(styles)
				classes[st] = id
				styles = append(styles, st)
			}
			content := c.Content
			if content == " " || content == "" {
				content = " "
			}
			fmt.Fprintf(&body, `<span class="s%d">%s</span>`, id, html.EscapeString(content))
		}
		body.WriteString("</div>\n")
	}

	cursor := "hidden"
	if s.CursorVisible {
		cursor = s.CursorShape.String()
	}
	caption := fmt.Sprintf("%s · %d×%d · cursor (%d,%d) %s · alt screen %t · mouse %s · bracketed paste %t · title %q",
		title, s.cols, s.rows, s.Cursor.X, s.Cursor.Y, cursor, s.AltScreen, s.Mouse, s.BracketedPaste, s.Title)

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html><head><meta charset=\"utf-8\">\n")
	fmt.Fprintf(&b, "<title>%s</title>\n<style>\n", html.EscapeString(title))
	fmt.Fprintf(&b, "html,body{margin:0;padding:0;background:%s;}\n", s.DefaultBg)
	fmt.Fprintf(&b, "#screen{width:%dpx;height:%dpx;overflow:hidden;background:%s;color:%s;"+
		"font-family:'DejaVu Sans Mono','Noto Sans Mono','Liberation Mono','Noto Color Emoji',monospace;"+
		"font-size:%dpx;line-height:%dpx;font-variant-ligatures:none;}\n",
		s.cols*cellW, s.rows*cellH, s.DefaultBg, s.DefaultFg, fontSize, cellH)
	fmt.Fprintf(&b, ".r{height:%dpx;white-space:nowrap;overflow:hidden;}\n", cellH)

	fmt.Fprintf(&b, "span{display:inline-block;width:%dpx;height:%dpx;overflow:hidden;vertical-align:top;white-space:pre;}\n", cellW, cellH)
	for id, st := range styles {
		fmt.Fprintf(&b, ".s%d{%s}\n", id, st.css())
	}
	b.WriteString("#caption{font:12px sans-serif;color:#999;background:#222;padding:6px 8px;white-space:pre-wrap;}\n")
	b.WriteString("</style></head><body>\n<div id=\"screen\">\n")
	b.WriteString(body.String())
	fmt.Fprintf(&b, "</div>\n<div id=\"caption\">%s</div>\n</body></html>\n", html.EscapeString(caption))
	return b.String()
}
