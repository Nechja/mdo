package filename

import "testing"

func TestUnportableNamesAreExplained(t *testing.T) {
	for name, want := range map[string]string{
		"plan?.md":      "“?” is not allowed in file names",
		"a\tb":          "control characters are not allowed",
		"notes/con.md":  "“con.md” is reserved on Windows",
		"Aux.txt":       "“Aux.txt” is reserved on Windows",
		"draft.":        "names cannot end with . or a space",
		"folder /a.md":  "names cannot end with . or a space",
		"../up/ok.md":   "",
		"Café 日本.md":    "",
		"console.md":    "",
		"projects/x.md": "",
	} {
		if got := Unportable(name, "file"); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}
