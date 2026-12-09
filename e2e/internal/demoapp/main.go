package main

import (
	"flag"
	"fmt"
	"hash/crc32"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type model struct {
	noActions bool

	width, height int

	key      string
	keyText  string
	keyCount int

	mouse      string
	mouseCount int
	trail      []string

	paste      string
	pasteCount int
	typedCRC   uint32

	input string

	focus   string
	clip    string
	profile string
	termBg  string

	allMotion  bool
	noMouse    bool
	noPaste    bool
	wantFocus  bool
	exitCode   int
	panicLater bool
}

func (m model) Init() tea.Cmd { return tea.RequestBackgroundColor }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height

	case tea.KeyPressMsg:
		m.key = msg.Keystroke()
		m.keyText = msg.Text
		m.keyCount++
		if !m.noActions {
			if next, cmd, handled := m.action(m.key); handled {
				return next, cmd
			}
		}
		m.typedCRC = crc32.Update(m.typedCRC, crc32.IEEETable, []byte(msg.Text))
		switch {
		case msg.Text != "":
			m.input += msg.Text
			if len(m.input) > 2*inputMax {
				m.input = tail(m.input, inputMax)
			}
		case m.key == "backspace":
			if r := []rune(m.input); len(r) > 0 {
				m.input = string(r[:len(r)-1])
			}
		case m.key == "enter":
			m.input = ""
		}

	case tea.MouseClickMsg:
		m.setMouse("click", msg.Mouse())
	case tea.MouseReleaseMsg:
		m.setMouse("release", msg.Mouse())
	case tea.MouseWheelMsg:
		m.setMouse("wheel", msg.Mouse())
	case tea.MouseMotionMsg:
		m.setMouse("motion", msg.Mouse())

	case tea.PasteMsg:
		m.paste = msg.Content
		m.pasteCount++

	case tea.FocusMsg:
		m.focus = "focused"
	case tea.BlurMsg:
		m.focus = "blurred"

	case tea.ClipboardMsg:
		m.clip = msg.Content

	case tea.ColorProfileMsg:
		m.profile = msg.Profile.String()

	case tea.BackgroundColorMsg:
		r, g, b, _ := msg.RGBA()
		m.termBg = fmt.Sprintf("#%02x%02x%02x", r>>8, g>>8, b>>8)

	case goPanicMsg:
		go func() { panic("demoapp: goroutine panic") }()

		time.Sleep(time.Hour)
	}
	return m, nil
}

type goPanicMsg struct{}

func (m model) action(key string) (tea.Model, tea.Cmd, bool) {
	switch key {
	case "ctrl+q":
		return m, tea.Quit, true
	case "ctrl+x":
		m.exitCode = 3
		return m, tea.Quit, true
	case "ctrl+y":
		return m, tea.SetClipboard(m.input), true
	case "ctrl+r":
		return m, func() tea.Msg { return tea.ReadClipboard() }, true
	case "ctrl+p":
		panic("demoapp: update panic")
	case "ctrl+g":
		return m, func() tea.Msg { return goPanicMsg{} }, true
	case "ctrl+t":
		m.allMotion = !m.allMotion
		m.noMouse = false
		return m, nil, true
	case "ctrl+n":
		m.noMouse = true
		return m, nil, true
	case "ctrl+b":
		m.noPaste = !m.noPaste
		return m, nil, true
	case "ctrl+f":
		m.wantFocus = !m.wantFocus
		return m, nil, true
	}
	return m, nil, false
}

func (m *model) setMouse(kind string, e tea.Mouse) {
	var mods []string
	for _, c := range []struct {
		mod  tea.KeyMod
		name string
	}{{tea.ModCtrl, "ctrl"}, {tea.ModAlt, "alt"}, {tea.ModShift, "shift"}} {
		if e.Mod.Contains(c.mod) {
			mods = append(mods, c.name)
		}
	}
	mod := strings.Join(mods, "+")
	if mod == "" {
		mod = "none"
	}
	m.mouse = fmt.Sprintf("%s %s x=%d y=%d mod=%s", kind, e.Button, e.X, e.Y, mod)
	m.mouseCount++

	trail := append(append([]string(nil), m.trail...), fmt.Sprintf("%c%d,%d", kind[0], e.X, e.Y))
	if len(trail) > trailLen {
		trail = trail[len(trail)-trailLen:]
	}
	m.trail = trail
}

const trailLen = 16

const inputMax = 400

func tail(s string, n int) string {
	i := len(s) - n
	for i < len(s) && !utf8.RuneStart(s[i]) {
		i++
	}
	return s[i:]
}

func envOr(name, unset string) string {
	if v, ok := os.LookupEnv(name); ok {
		return v
	}
	return unset
}

const sgrReset = "\x1b[m"

func styledLine() string {
	samples := []string{
		"\x1b[38;2;255;0;128mFGFG",
		"\x1b[48;2;0;64;255mBGBG",
		"\x1b[38;2;10;20;30;48;2;200;210;220mBOTH",
		"\x1b[1mBOLD",
		"\x1b[3mITAL",
		"\x1b[4mUNDR",
		"\x1b[9mSTRK",
		"\x1b[7mREVR",
		"\x1b[2mFAIN",
		"\x1b[4:3;58;2;255;128;0mCURL",
		"\x1b[31mRED1",
		"\x1b[38;5;208mIDX8",
		"\x1b[1;3;4;9;38;2;1;2;3;48;2;250;251;252mALLA",
	}
	var b strings.Builder
	for i, s := range samples {
		if i > 0 {
			b.WriteByte(' ')
		}
		b.WriteString(s)
		b.WriteString(sgrReset)
	}
	return b.String()
}

func head(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

func (m model) View() tea.View {
	const inputPrefix = "input: "
	focus := m.focus
	if focus == "" {
		focus = "unknown"
	}
	mouseMode := "cell"
	switch {
	case m.noMouse:
		mouseMode = "none"
	case m.allMotion:
		mouseMode = "all"
	}
	lines := []string{
		"RIG DEMO",
		fmt.Sprintf("size: %dx%d", m.width, m.height),
		fmt.Sprintf("key: %s text=%q n=%d", m.key, m.keyText, m.keyCount),
		fmt.Sprintf("mouse: %s n=%d", m.mouse, m.mouseCount),
		fmt.Sprintf("paste: %q n=%d", head(m.paste, 400), m.pasteCount),
		styledLine(),
		"wide: 日本語|😀|é|x",
		inputPrefix + m.input,
		fmt.Sprintf("focus: %s clip: %q", focus, m.clip),
		fmt.Sprintf("modes: mouse=%s paste=%s focus=%s", mouseMode, onOff(!m.noPaste), onOff(m.wantFocus)),
		"trail: " + strings.Join(m.trail, " "),
		fmt.Sprintf("env: TERM=%s COLORTERM=%s NO_COLOR=%s LANG=%s",
			envOr("TERM", "unset"), envOr("COLORTERM", "unset"), envOr("NO_COLOR", "unset"), envOr("LANG", "unset")),
		"home: " + envOr("HOME", "unset"),
		"config: " + envOr("MDO_CONFIG_DIR", "unset"),
		fmt.Sprintf("term: profile=%s bg=%s", m.profile, m.termBg),
		fmt.Sprintf("bytes: paste=%d crc=%08x typed=%08x", len(m.paste), crc32.ChecksumIEEE([]byte(m.paste)), m.typedCRC),
	}

	v := tea.NewView(strings.Join(lines, "\n"))
	v.AltScreen = true
	switch {
	case m.noMouse:
		v.MouseMode = tea.MouseModeNone
	case m.allMotion:
		v.MouseMode = tea.MouseModeAllMotion
	default:
		v.MouseMode = tea.MouseModeCellMotion
	}
	v.DisableBracketedPasteMode = m.noPaste
	v.ReportFocus = m.wantFocus
	v.WindowTitle = fmt.Sprintf("demoapp keys=%d", m.keyCount)
	cur := tea.NewCursor(ansi.StringWidth(inputPrefix+m.input), 7)
	cur.Shape = tea.CursorBar
	cur.Blink = false
	v.Cursor = cur
	return v
}

func main() {
	noActions := flag.Bool("noactions", false, "echo every key instead of acting on the action keys")
	flag.Parse()

	final, err := tea.NewProgram(model{noActions: *noActions}).Run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "demoapp:", err)
		os.Exit(1)
	}
	if m, ok := final.(model); ok && m.exitCode != 0 {
		os.Exit(m.exitCode)
	}
}
