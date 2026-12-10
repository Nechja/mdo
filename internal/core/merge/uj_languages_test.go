package merge

import (
	"slices"
	"strings"
	"testing"
)

func TestUJSentencesAcrossLanguages(t *testing.T) {
	nb := "\u00a0"
	for _, tc := range []struct {
		line string
		want []string
	}{
		{"Il cita des auteurs, p. ex. Hugo et Balzac. Puis il partit.", []string{"Il cita des auteurs, p. ex. Hugo et Balzac.", " Puis il partit."}},
		{"Voir le chap. Trois pour la suite. Rien ne change.", []string{"Voir le chap. Trois pour la suite.", " Rien ne change."}},
		{"Il habite env. Lyon depuis longtemps. Personne ne sait.", []string{"Il habite env. Lyon depuis longtemps.", " Personne ne sait."}},
		{"« Sortez. » Elle claqua la porte. « Jamais ! » hurla Jeanne.", []string{"« Sortez. »", " Elle claqua la porte.", " « Jamais ! » hurla Jeanne."}},
		{"«" + nb + "Venez." + nb + "» Marc obéit aussitôt.", []string{"«" + nb + "Venez." + nb + "»", " Marc obéit aussitôt."}},
		{"Le train arriva enfin." + nb + "«" + nb + "Bonjour" + nb + "», dit Odile.", []string{"Le train arriva enfin.", nb + "«" + nb + "Bonjour" + nb + "», dit Odile."}},
		{"Odile hésita… Puis elle entra.", []string{"Odile hésita…", " Puis elle entra."}},
		{"Ich kaufe Obst, z. B. Äpfel und Birnen. Dann gehe ich.", []string{"Ich kaufe Obst, z. B. Äpfel und Birnen.", " Dann gehe ich."}},
		{"Er schläft, d. h. Ruhe ist wichtig. Morgen arbeitet er.", []string{"Er schläft, d. h. Ruhe ist wichtig.", " Morgen arbeitet er."}},
		{"Wir brauchen Mehl, Zucker usw. Später backen wir.", []string{"Wir brauchen Mehl, Zucker usw. Später backen wir."}},
		{"Am 9. Dezember schneite es überall. Niemand fuhr.", []string{"Am 9. Dezember schneite es überall.", " Niemand fuhr."}},
		{"»Geh nach Hause.« Dann ging sie hinaus.", []string{"»Geh nach Hause.«", " Dann ging sie hinaus."}},
		{"Sie lachte leise. »Komm herein!« Er zögerte.", []string{"Sie lachte leise.", " »Komm herein!«", " Er zögerte."}},
		{"Compré fruta, p. ej. Manzanas verdes. Luego volví.", []string{"Compré fruta, p. ej. Manzanas verdes.", " Luego volví."}},
		{"Llegaste tarde. ¿Dónde estabas? ¡Contesta!", []string{"Llegaste tarde.", " ¿Dónde estabas?", " ¡Contesta!"}},
		{"Ana preguntó despacio. ¿Vienes mañana? Nadie respondió.", []string{"Ana preguntó despacio.", " ¿Vienes mañana?", " Nadie respondió."}},
		{"Bring snacks, e.g. Pretzels and grapes. We start early.", []string{"Bring snacks, e.g. Pretzels and grapes.", " We start early."}},
		{"We sat. Then rain fell.", []string{"We sat.", " Then rain fell."}},
		{"The meeting finished early. Everyone cheered.", []string{"The meeting finished early.", " Everyone cheered."}},
	} {
		got := Sentences(tc.line)
		if strings.Join(got, "") != tc.line || !slices.Equal(got, tc.want) {
			t.Errorf("%q:\n got %q\nwant %q", tc.line, got, tc.want)
		}
	}
}

func TestUJEditsAroundAShortAbbreviationConflictInsteadOfSplicing(t *testing.T) {
	for _, tc := range []struct{ base, mine, theirs string }{
		{"Marc arriva tard, p. ex. Vers minuit il dormait.", "Marc arriva très tard, p. ex. Vers minuit il dormait.", "Marc arriva tard, p. ex. Vers une heure il dormait."},
		{"Sie las viel, z. B. Romane von Fontane.", "Sie las sehr viel, z. B. Romane von Fontane.", "Sie las viel, z. B. Gedichte von Fontane."},
		{"Leyó mucho, p. ej. Novelas de Galdós.", "Leyó muchísimo, p. ej. Novelas de Galdós.", "Leyó mucho, p. ej. Cuentos de Galdós."},
		{"Read the notes, cf. Appendix two below.", "Read all the notes, cf. Appendix two below.", "Read the notes, cf. Appendix three below."},
	} {
		r := Three([]string{tc.base}, []string{tc.mine}, []string{tc.theirs}, true)
		if r.Conflicts != 1 || r.Mine[0] != tc.mine || r.Theirs[0] != tc.theirs {
			t.Errorf("%q spliced: %+v", tc.base, r)
		}
	}
}

func TestUJGuillemetSentencesStillMergeSeparately(t *testing.T) {
	base := []string{"« Sortez. » Elle claqua la porte. Le silence revint dans la maison."}
	mine := []string{"« Sortez. » Elle claqua la porte, furieuse. Le silence revint dans la maison."}
	theirs := []string{"« Sortez. » Elle claqua la porte. Le silence revint enfin dans la maison."}
	r := Three(base, mine, theirs, true)
	want := "« Sortez. » Elle claqua la porte, furieuse. Le silence revint enfin dans la maison."
	if r.Conflicts != 0 || r.Mine[0] != want {
		t.Fatalf("got %+v", r)
	}
}

func TestUJKeepBothDoesNotRepeatUnchangedSentences(t *testing.T) {
	for _, tc := range []struct{ old, cur, want string }{
		{"« Sortez. » Elle claqua la porte. « Jamais ! » hurla Jeanne. Le silence revint.", "« Sortez. » Elle claqua la porte, tremblante. « Jamais ! » hurla Jeanne. Le silence revint.", "« Sortez. » Elle claqua la porte. Elle claqua la porte, tremblante. « Jamais ! » hurla Jeanne. Le silence revint."},
		{"Odile hésita… Puis elle entra. Rien.", "Odile hésita… Puis elle sortit. Rien.", "Odile hésita… Puis elle entra. Puis elle sortit. Rien."},
		{"Llegaste tarde. ¿Dónde estabas? Nadie respondió.", "Llegaste tarde. ¿Con quién estabas? Nadie respondió.", "Llegaste tarde. ¿Dónde estabas? ¿Con quién estabas? Nadie respondió."},
	} {
		got := Both([]string{tc.old}, []string{tc.cur}, true)
		if !slices.Equal(got, []string{tc.want}) {
			t.Errorf("got %q\nwant %q", got, tc.want)
		}
	}
	old := []string{"Der Zug kam pünktlich. Alle stiegen ein.", "Die Fahrt dauerte lange. Niemand sprach."}
	cur := []string{"Der Zug kam pünktlich. Alle stiegen schweigend ein.", "Die Fahrt dauerte lange. Niemand sprach."}
	got := Both(old, cur, true)
	want := []string{"Der Zug kam pünktlich. Alle stiegen ein. Alle stiegen schweigend ein.", "Die Fahrt dauerte lange. Niemand sprach."}
	if !slices.Equal(got, want) {
		t.Fatalf("lines of one paragraph: got %q", got)
	}
}
