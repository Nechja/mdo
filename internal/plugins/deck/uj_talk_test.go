package deck

import "testing"

func TestUJTalkLengthReadsTheWaysPeopleWriteIt(t *testing.T) {
	for value, want := range map[string]int{
		"20": 20, "20m": 20, "20 min": 20, "20 mins": 20, "20 Minuten": 20, "20 minutos": 20, "20 minutes": 20,
		"1h": 60, "1 h": 60, "1 Stunde": 60, "2 horas": 120, "1 heure": 60, "1 uur": 60, "1 ora": 60,
		"1:30": 90, "0:45": 45, "1h30": 90, "1h 30m": 90, "1 h 30 min": 90, "1.5h": 90, "1,5 h": 90, "90s": 2,
	} {
		got, ok := talkMinutes(value)
		if !ok || got != want {
			t.Errorf("%q read as %d minutes (ok %v), want %d", value, got, ok, want)
		}
	}
	for _, bad := range []string{"soon", "20 30", "1:75", "h", "-5", "20 parsecs", "0", ":"} {
		if got, ok := talkMinutes(bad); ok {
			t.Errorf("%q accepted as %d minutes", bad, got)
		}
	}
	if got, ok := talkMinutes(""); !ok || got != 0 {
		t.Errorf("empty should remove the length, got %d %v", got, ok)
	}
}
