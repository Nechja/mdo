package spell

import "testing"

var commonMisspellings = [][2]string{
	{"tounge", "tongue"}, {"sieze", "seize"}, {"wierd", "weird"}, {"freind", "friend"},
	{"recieve", "receive"}, {"beleive", "believe"}, {"acheive", "achieve"}, {"peice", "piece"},
	{"thier", "their"}, {"teh", "the"}, {"adn", "and"}, {"waht", "what"},
	{"taht", "that"}, {"becuase", "because"}, {"beacuse", "because"}, {"freinds", "friends"},
	{"abotu", "about"}, {"abuot", "about"}, {"agian", "again"}, {"almsot", "almost"},
	{"alwasy", "always"}, {"anohter", "another"}, {"aroudn", "around"}, {"availabe", "available"},
	{"basicaly", "basically"}, {"beatiful", "beautiful"}, {"beutiful", "beautiful"}, {"buisness", "business"},
	{"calender", "calendar"}, {"catagory", "category"}, {"cemetary", "cemetery"}, {"changable", "changeable"},
	{"collegue", "colleague"}, {"comittee", "committee"}, {"concious", "conscious"}, {"curiousity", "curiosity"},
	{"definate", "definite"}, {"desparate", "desperate"}, {"dissapoint", "disappoint"}, {"ecstacy", "ecstasy"},
	{"embarras", "embarrass"}, {"exagerate", "exaggerate"}, {"excede", "exceed"}, {"experiance", "experience"},
	{"facinating", "fascinating"}, {"fourty", "forty"}, {"gaurd", "guard"}, {"gratefull", "grateful"},
	{"garantee", "guarantee"}, {"harrass", "harass"}, {"heigth", "height"}, {"humerous", "humorous"},
	{"ignorence", "ignorance"}, {"inteligence", "intelligence"}, {"intresting", "interesting"}, {"jewelery", "jewelry"},
	{"liason", "liaison"}, {"lisence", "license"}, {"maintainance", "maintenance"},
	{"manuever", "maneuver"}, {"millenium", "millennium"}, {"miniture", "miniature"}, {"mischevious", "mischievous"},
	{"occurence", "occurrence"}, {"oppurtunity", "opportunity"}, {"parralel", "parallel"},
	{"pavillion", "pavilion"}, {"perseverence", "perseverance"}, {"playwrite", "playwright"}, {"priviledge", "privilege"},
	{"pronounciation", "pronunciation"}, {"questionaire", "questionnaire"}, {"reccomend", "recommend"}, {"relevent", "relevant"},
	{"religous", "religious"}, {"restaraunt", "restaurant"}, {"rythm", "rhythm"}, {"shedule", "schedule"},
	{"seperately", "separately"}, {"sargent", "sergeant"}, {"supercede", "supersede"}, {"tendancy", "tendency"},
	{"threshhold", "threshold"}, {"tyrany", "tyranny"}, {"vaccum", "vacuum"}, {"vegtable", "vegetable"},
	{"wensday", "Wednesday"}, {"wich", "which"}, {"yeild", "yield"}, {"recomend", "recommend"},
	{"gobernment", "government"}, {"nwe", "new"}, {"knwo", "know"},
	{"jsut", "just"}, {"liek", "like"}, {"sohuld", "should"}, {"wokr", "work"},
}

const commonMisspellingsFloor = 97

func TestSuggestTopOneAccuracyOnCommonMisspellings(t *testing.T) {
	c := newChecker(t, EnUS)
	hits, total := 0, 0
	for _, tt := range commonMisspellings {
		if c.Check(tt[0]) {
			continue
		}
		total++
		got := c.Suggest(tt[0], 3)
		if len(got) > 0 && got[0] == tt[1] {
			hits++
			continue
		}
		t.Logf("Suggest(%q) = %q, want %q first", tt[0], got, tt[1])
	}
	t.Logf("top-1 accuracy %d/%d", hits, total)
	if hits < commonMisspellingsFloor {
		t.Errorf("top-1 accuracy fell to %d/%d, the floor is %d", hits, total, commonMisspellingsFloor)
	}
}

func TestSuggestPrefersTranspositionsAndDisplacedLettersOverArbitraryEdits(t *testing.T) {
	c := newChecker(t, EnUS)
	for _, tt := range [][2]string{{"tounge", "tongue"}, {"sieze", "seize"}, {"collegue", "colleague"}, {"lisence", "license"}} {
		if got := c.Suggest(tt[0], 3); len(got) == 0 || got[0] != tt[1] {
			t.Errorf("Suggest(%q) = %q, want %q first", tt[0], got, tt[1])
		}
	}
}

func TestSuggestSoundAlikeSpellingsReachPastTwoEditsOnlyForLongWords(t *testing.T) {
	c := newChecker(t, EnUS)
	for _, tt := range [][2]string{{"playwrite", "playwright"}, {"sargent", "sergeant"}, {"fourty", "forty"}, {"brite", "bright"}, {"paris", "Paris"}, {"wich", "which"}} {
		if got := c.Suggest(tt[0], 3); len(got) == 0 || got[0] != tt[1] {
			t.Errorf("Suggest(%q) = %q, want %q first", tt[0], got, tt[1])
		}
	}
	if got := c.Suggest("wite", 3); len(got) > 0 && got[0] == "wight" {
		t.Errorf("Suggest(wite) = %q: a rare sound-alike must not jump ahead of one-edit words in a short word", got)
	}
}
