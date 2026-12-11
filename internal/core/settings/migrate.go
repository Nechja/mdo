package settings

import "fmt"

type Migration func(raw map[string]any) (note string)

var migrations = map[int]Migration{1: autosaveOnByDefault, 2: keepRainbowWhereThemeUnset}

const earlierDefaultTheme = "rainbow-dark"

func keepRainbowWhereThemeUnset(raw map[string]any) string {
	if len(raw) == 0 {
		return ""
	}
	if _, set := raw["theme"]; !set {
		raw["theme"] = earlierDefaultTheme
	}
	return ""
}

func autosaveOnByDefault(raw map[string]any) string {
	table, _ := raw["autosave"].(map[string]any)
	if table == nil || table["mode"] != AutosaveOff || !isInt(table["delay_ms"], 1500) {
		return ""
	}
	table["mode"], table["delay_ms"] = AutosaveAfterDelay, int64(1000)
	return ""
}

func isInt(v any, want int64) bool {
	switch n := v.(type) {
	case int64:
		return n == want
	case int:
		return int64(n) == want
	}
	return false
}

func Migrate(raw map[string]any) []string {
	return migrate(raw, CurrentVersion, migrations)
}

func migrate(raw map[string]any, current int, steps map[int]Migration) []string {
	v := 1
	switch n := raw["version"].(type) {
	case int64:
		v = int(n)
	case int:
		v = n
	}
	if v < 1 {
		v = 1
	}
	var notes []string
	if v > current {
		return []string{fmt.Sprintf("config was written by a newer version of mdo (schema %d, this build understands %d); settings it does not know are kept but ignored", v, current)}
	}
	for ; v < current; v++ {
		if step := steps[v]; step != nil {
			if note := step(raw); note != "" {
				notes = append(notes, note)
			}
		}
	}
	raw["version"] = int64(current)
	return notes
}
