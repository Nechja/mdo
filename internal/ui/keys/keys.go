package keys

import (
	"slices"
	"strings"
	"sync/atomic"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

func Name(msg tea.KeyPressMsg) string {
	return msg.String()
}

func Text(msg tea.KeyPressMsg) string {
	if msg.Mod&(tea.ModCtrl|tea.ModAlt|tea.ModMeta|tea.ModSuper|tea.ModHyper) != 0 {
		return ""
	}
	return msg.Text
}

func Normalize(binding string) string {
	steps := strings.Fields(strings.ToLower(binding))
	for i, step := range steps {
		steps[i] = normalizeStep(step)
	}
	return strings.Join(steps, " ")
}

var modifierOrder = []string{"ctrl", "alt", "shift", "meta", "hyper", "super"}

func normalizeStep(step string) string {
	if step == "+" || !strings.Contains(step, "+") {
		return aliasKey(step)
	}
	parts := strings.Split(step, "+")
	key := parts[len(parts)-1]
	mods := parts[:len(parts)-1]
	if key == "" {
		key = "+"
		mods = parts[:len(parts)-2]
	}
	var ordered []string
	for _, m := range modifierOrder {
		if slices.Contains(mods, m) || (m == "ctrl" && slices.Contains(mods, "control")) {
			ordered = append(ordered, m)
		}
	}
	return strings.Join(append(ordered, aliasKey(key)), "+")
}

func aliasKey(key string) string {
	switch key {
	case "escape":
		return "esc"
	case "return":
		return "enter"
	case "pageup":
		return "pgup"
	case "pagedown", "pgdn":
		return "pgdown"
	case "del":
		return "delete"
	case "ins":
		return "insert"
	case " ":
		return "space"
	}
	return key
}

func RequiresEnhancement(binding string) bool {
	for _, step := range strings.Fields(binding) {
		if stepRequiresEnhancement(step) {
			return true
		}
	}
	return false
}

func stepRequiresEnhancement(step string) bool {
	parts := strings.Split(step, "+")
	key := parts[len(parts)-1]
	mods := parts[:len(parts)-1]
	ctrl, shift := slices.Contains(mods, "ctrl"), slices.Contains(mods, "shift")
	if slices.Contains(mods, "super") || slices.Contains(mods, "hyper") || slices.Contains(mods, "meta") {
		return true
	}
	single := utf8.RuneCountInString(key) == 1
	switch {
	case ctrl && shift && single:
		return true
	case ctrl && single:
		r, _ := utf8.DecodeRuneInString(key)
		legacyLetter := unicode.IsLower(r) && r < utf8.RuneSelf && r != 'i' && r != 'm'
		return !legacyLetter && !strings.ContainsRune(`\]^_@/`, r)
	case ctrl && (key == "tab" || key == "enter" || key == "backspace" || key == "esc" || key == "space"):
		return key != "space" || shift
	case shift && (key == "enter" || key == "backspace" || key == "space" || key == "esc"):
		return true
	}
	return false
}

func Display(binding string) string {
	steps := strings.Fields(binding)
	for i, step := range steps {
		parts := strings.Split(step, "+")
		if step == "+" {
			parts = []string{"+"}
		} else if strings.HasSuffix(step, "++") {
			parts = append(strings.Split(strings.TrimSuffix(step, "++"), "+"), "+")
		}
		for j, p := range parts {
			parts[j] = displayPart(p)
		}
		steps[i] = strings.Join(parts, "+")
	}
	return strings.Join(steps, " ")
}

var displayNames = map[string]string{
	"ctrl": "Ctrl", "alt": "Alt", "shift": "Shift", "meta": "Meta", "super": "Super", "hyper": "Hyper",
	"esc": "Esc", "enter": "Enter", "tab": "Tab", "space": "Space", "backspace": "Backspace",
	"delete": "Del", "insert": "Ins", "home": "Home", "end": "End", "pgup": "PgUp", "pgdown": "PgDn",
}

type ArrowNames struct {
	Up, Down, Left, Right string
}

var arrowNames atomic.Pointer[ArrowNames]

func ShowArrowsAs(names ArrowNames) { arrowNames.Store(&names) }

func arrowName(key string) (string, bool) {
	names := arrowNames.Load()
	if names == nil {
		names = &ArrowNames{Up: "↑", Down: "↓", Left: "←", Right: "→"}
	}
	switch key {
	case "up":
		return names.Up, true
	case "down":
		return names.Down, true
	case "left":
		return names.Left, true
	case "right":
		return names.Right, true
	}
	return "", false
}

func displayPart(p string) string {
	if name, ok := arrowName(p); ok {
		return name
	}
	if name, ok := displayNames[p]; ok {
		return name
	}
	if len(p) > 1 && p[0] == 'f' && strings.Trim(p[1:], "0123456789") == "" {
		return strings.ToUpper(p)
	}
	return strings.ToUpper(p)
}
