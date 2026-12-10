package links

import "testing"

func TestUJReplaceKeepingTheCaseOfEachOccurrence(t *testing.T) {
	for _, tc := range []struct {
		find, with, line, want string
		whole                  bool
		n                      int
	}{
		{"Hélène", "Héloïse", "Hélène dort. HÉLÈNE crie. hélène rit. Hélènes.", "Héloïse dort. HÉLOÏSE crie. héloïse rit. Hélènes.", true, 3},
		{"Hélène", "Héloïse", "Hélènes multiples.", "Héloïses multiples.", false, 1},
		{"straße", "Weg", "Die STRASSE und die Straße.", "Die STRASSE und die Weg.", true, 1},
		{"müller", "Schmidt", "MÜLLER, Müller und müller.", "SCHMIDT, Schmidt und schmidt.", true, 3},
		{"josé", "Ana María", "JOSÉ llegó; José y josé.", "ANA MARÍA llegó; Ana María y ana maría.", true, 3},
		{"acme", "Zenith Labs", "AcMe and ACME and acme.", "Zenith Labs and ZENITH LABS and zenith labs.", true, 3},
		{"Ola", "Kari", "Olav and OLA.", "Olav and KARI.", true, 1},
	} {
		got, n := replaceKeepingCase(tc.find, tc.with, tc.whole)(tc.line)
		if got != tc.want || n != tc.n {
			t.Errorf("%q → %q in %q:\n got %q (%d)\nwant %q (%d)", tc.find, tc.with, tc.line, got, n, tc.want, tc.n)
		}
	}
}
