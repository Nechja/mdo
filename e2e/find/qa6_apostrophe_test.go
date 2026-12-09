package find_test

import "testing"

func TestQA6WholeWordDoesNotStopInsideAContraction(t *testing.T) {
	t.Parallel()
	f := open(t, "don't, don’t, don\n", setup{})
	f.search("don")
	f.WaitFor("1 of 3")
	f.Press("alt+w")
	f.pressed("ab")
	f.WaitFor("1 of 1")
}

func TestQA6ARegexDotTakesTheWholeAccentedLetter(t *testing.T) {
	t.Parallel()
	f := open(t, "café\n", setup{})
	f.openFind()
	f.Press("alt+r")
	f.Type(`f.`)
	f.WaitFor("1 of 1")
	f.openReplace()
	f.Type("[$0]")
	f.Press("alt+a")
	f.WaitFor("Replaced 1 occurrence")
	f.save("ca[fé]\n")
}
