package find_test

import "testing"

func TestQC6ReplacingWithAGroupFollowedByADigitKeepsTheGroup(t *testing.T) {
	t.Parallel()
	f := open(t, "price 5\nprice 7\n", setup{})
	f.openFind()
	f.Press("alt+r")
	f.pressed(".*")
	f.Type(`(\d+)`)
	f.WaitFor("1 of 2")
	f.openReplace()
	f.Type("$10")
	f.Press("alt+a")
	f.WaitFor("Replaced 2 occurrences")
	f.save("price 50\nprice 70\n")
	f.Press("ctrl+z")
	f.save("price 5\nprice 7\n")
}
