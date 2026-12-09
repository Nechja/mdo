package rig

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Mod int

const (
	Shift Mod = 1 << iota
	Alt
	Ctrl
)

type keySpec struct {
	mods Mod

	name string

	char rune
}

type specialKey struct {
	letter byte
	ss3    bool

	tilde int

	c0    string
	kitty int
}

var specialKeys = map[string]specialKey{
	"up":        {letter: 'A'},
	"down":      {letter: 'B'},
	"right":     {letter: 'C'},
	"left":      {letter: 'D'},
	"home":      {letter: 'H'},
	"end":       {letter: 'F'},
	"insert":    {tilde: 2},
	"delete":    {tilde: 3},
	"pgup":      {tilde: 5},
	"pgdown":    {tilde: 6},
	"f1":        {letter: 'P', ss3: true},
	"f2":        {letter: 'Q', ss3: true},
	"f3":        {letter: 'R', ss3: true},
	"f4":        {letter: 'S', ss3: true},
	"f5":        {tilde: 15},
	"f6":        {tilde: 17},
	"f7":        {tilde: 18},
	"f8":        {tilde: 19},
	"f9":        {tilde: 20},
	"f10":       {tilde: 21},
	"f11":       {tilde: 23},
	"f12":       {tilde: 24},
	"enter":     {c0: "\r", kitty: 13},
	"tab":       {c0: "\t", kitty: 9},
	"backspace": {c0: "\x7f", kitty: 127},
	"esc":       {c0: "\x1b", kitty: 27},
	"space":     {c0: " ", kitty: 32},
}

var keyAliases = map[string]string{
	"escape":   "esc",
	"return":   "enter",
	"del":      "delete",
	"ins":      "insert",
	"pageup":   "pgup",
	"pagedown": "pgdown",
	"pgdn":     "pgdown",
}

func parseKey(name string) (keySpec, error) {
	var k keySpec
	rest := name
	for {
		i := strings.Index(rest, "+")

		if i <= 0 || i == len(rest)-1 {
			break
		}
		switch strings.ToLower(rest[:i]) {
		case "ctrl", "control":
			k.mods |= Ctrl
		case "alt", "meta", "option":
			k.mods |= Alt
		case "shift":
			k.mods |= Shift
		default:
			return k, fmt.Errorf("unknown modifier %q in key %q (want ctrl, alt or shift)", rest[:i], name)
		}
		rest = rest[i+1:]
	}
	if rest == "" {
		return k, fmt.Errorf("key %q names no key", name)
	}
	if r, n := utf8.DecodeRuneInString(rest); n == len(rest) && r != utf8.RuneError {
		if r == ' ' {
			k.name = "space"
			return k, nil
		}
		if unicode.IsControl(r) {
			return k, fmt.Errorf("key %q is a control character; use its name, such as enter, tab or esc", name)
		}
		k.char = r
		return k, nil
	}
	lower := strings.ToLower(rest)
	if alias, ok := keyAliases[lower]; ok {
		lower = alias
	}
	if _, ok := specialKeys[lower]; !ok {
		return k, fmt.Errorf("unknown key name %q in %q; Press takes key names (enter, esc, tab, up, f5, ctrl+s, alt+x, ...), use Type for text", rest, name)
	}
	k.name = lower
	return k, nil
}

func modParam(m Mod) int {
	p := 1
	if m&Shift != 0 {
		p += 1
	}
	if m&Alt != 0 {
		p += 2
	}
	if m&Ctrl != 0 {
		p += 4
	}
	return p
}

type keyState struct {
	kitty      bool
	cursorKeys bool
}

const noLegacy = "has no encoding in a legacy terminal, so no program could receive it there; start the program with rig.Options{Keyboard: rig.KeyboardKitty} to test it"

func encodeKey(name string, st keyState) (string, error) {
	k, err := parseKey(name)
	if err != nil {
		return "", err
	}
	if k.name != "" {
		return encodeSpecial(name, k, st)
	}
	return encodeChar(name, k, st)
}

func encodeSpecial(name string, k keySpec, st keyState) (string, error) {
	sk := specialKeys[k.name]
	mod := modParam(k.mods)
	switch {
	case sk.letter != 0:
		if k.mods != 0 {
			return fmt.Sprintf("\x1b[1;%d%c", mod, sk.letter), nil
		}

		if sk.ss3 || st.cursorKeys {
			return "\x1bO" + string(sk.letter), nil
		}
		return "\x1b[" + string(sk.letter), nil

	case sk.tilde != 0:
		if k.mods != 0 {
			return fmt.Sprintf("\x1b[%d;%d~", sk.tilde, mod), nil
		}
		return fmt.Sprintf("\x1b[%d~", sk.tilde), nil
	}

	if st.kitty {

		if k.mods == 0 && k.name != "esc" {
			return sk.c0, nil
		}
		if k.name == "space" && k.mods == Shift {
			return " ", nil
		}
		if k.mods == 0 {
			return fmt.Sprintf("\x1b[%du", sk.kitty), nil
		}
		return fmt.Sprintf("\x1b[%d;%du", sk.kitty, mod), nil
	}

	alt := ""
	if k.mods&Alt != 0 {
		alt = "\x1b"
	}
	switch k.mods &^ Alt {
	case 0:
		return alt + sk.c0, nil
	case Shift:
		if k.name == "tab" {
			if alt != "" {
				return "\x1b[1;4Z", nil
			}
			return "\x1b[Z", nil
		}
	case Ctrl:
		switch k.name {
		case "space":
			return alt + "\x00", nil
		case "backspace":

			return alt + "\x08", nil
		}
	}
	return "", fmt.Errorf("key %q %s", name, noLegacy)
}

func encodeChar(name string, k keySpec, st keyState) (string, error) {
	r := k.char
	if st.kitty && k.mods&(Ctrl|Alt) != 0 {

		if unicode.IsUpper(r) {
			r = unicode.ToLower(r)
			k.mods |= Shift
		} else if k.mods&Shift != 0 && !unicode.IsLetter(r) {
			return "", fmt.Errorf("key %q: shift with a symbol depends on the keyboard layout; name the shifted symbol instead, as in ctrl+?", name)
		}
		return fmt.Sprintf("\x1b[%d;%du", r, modParam(k.mods)), nil
	}

	alt := ""
	if k.mods&Alt != 0 {
		alt = "\x1b"
	}
	if k.mods&Shift != 0 {
		if !unicode.IsLetter(r) {
			return "", fmt.Errorf("key %q: shift with a symbol depends on the keyboard layout; name the shifted symbol instead, or use Type", name)
		}
		if k.mods&Ctrl != 0 {
			return "", fmt.Errorf("key %q %s", name, noLegacy)
		}
		r = unicode.ToUpper(r)
	}
	if k.mods&Ctrl == 0 {
		return alt + string(r), nil
	}

	switch {
	case r >= 'a' && r <= 'z':
		return alt + string(r-'a'+1), nil
	case r == '@':
		return alt + "\x00", nil
	case r >= '[' && r <= '_':
		return alt + string(r-'@'), nil
	case r == '/':

		return alt + "\x1f", nil
	}
	if r >= 'A' && r <= 'Z' {
		return "", fmt.Errorf("key %q %s (a legacy terminal sends the same byte for ctrl+%c and ctrl+shift+%c)",
			name, noLegacy, unicode.ToLower(r), unicode.ToLower(r))
	}
	return "", fmt.Errorf("key %q %s", name, noLegacy)
}
