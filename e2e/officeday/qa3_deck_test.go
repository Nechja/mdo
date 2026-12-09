package officeday_test

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func chrome() string {
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

const icon = "```pixels\nsize: 4x4\npalette:\n  .: transparent\n  r: #E40303 red\n---\nrr..\nrr..\n..rr\n..rr\n```"

func newSlide(tm *rig.Term, number int, lines ...string) {
	tm.Press("alt+shift+n")
	tm.WaitFor("Slide " + strconv.Itoa(number) + "/" + strconv.Itoa(number))
	for i, line := range lines {
		if i > 0 {
			tm.Press("enter")
		}
		if strings.Contains(line, "\n") {
			tm.Paste(line)
			continue
		}
		tm.Type(line)
	}
}

func TestQA3MeetingDeckWrittenRehearsedPresentedAndExportedAsSlides(t *testing.T) {
	t.Parallel()
	browser := chrome()
	tm := start(t, day{})
	tm.WaitFor("New Presentation")
	tm.Press("ctrl+n")
	tm.WaitFor("Untitled-1")
	tm.Type("# Q4 Review")
	tm.Press("enter", "enter")
	tm.Type("Team sync, December")
	newSlide(tm, 2, "Agenda", "", "- Numbers", "Roadmap", "Risks", "", "<!-- notes: keep it to ten minutes -->")
	newSlide(tm, 3, "Numbers", "", "| Quarter | Revenue |\n|---|---:|\n| Q3 | $100 |\n| Q4 | $140 |\n| Total | =SUM(B2:B3) |\n")
	newSlide(tm, 4, "Code", "", "```go\nfmt.Println(\"ship it\")\n```\n")
	newSlide(tm, 5, "Logo", "", icon+"\n")
	newSlide(tm, 6, "Risks", "", "1. Hiring", "Scope")
	newSlide(tm, 7, "Timeline", "", "- Jan: plan", "Feb: build")
	newSlide(tm, 8, "Questions?")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	tm.Type("Meeting.md")
	tm.Press("enter")
	tm.WaitFor("Meeting.md ×")

	tm.Press("f5")
	tm.WaitFor("1 / 8")
	tm.Press("right")
	tm.WaitFor("2 / 8")
	tm.Press("n")
	s := tm.WaitFor("keep it to ten minutes")
	if !s.Contains("Elapsed") || !s.Contains("NEXT") {
		t.Fatalf("presenter view lacks the timer or the next slide:\n%s", s.Text())
	}
	tm.Press("right")
	s = tm.WaitFor("3 / 8")
	if !s.Contains("$240.00") {
		t.Fatalf("the slide table does not total the money column:\n%s", s.Text())
	}
	tm.Press("n")
	tm.WaitGone("NEXT")
	tm.Type("8")
	tm.Press("enter")
	tm.WaitFor("8 / 8")
	tm.Press("esc")
	tm.WaitFor("Slide 8/8")

	x, y := find(t, tm.Screen(), "## Questions?")
	tm.Click(x+len("## Questions?")+3, y)
	tm.WaitFor("Col 14")
	tm.Type(" Thanks!")
	tm.WaitFor("## Questions? Thanks!")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Meeting.md")
	if browser == "" {
		harness.Quit(t, tm)
		t.Skip("no Chrome or Chromium on PATH")
	}
	palette(tm, "slides to pdf", "Deck: Export Slides to PDF")
	tm.WaitFor("Exported 8 slides to exports/Meeting.pdf", 90*time.Second)
	pdf := harness.ReadFile(t, filepath.Join(tm.Dir(), "exports", "Meeting.pdf"))
	if !strings.Contains(pdf, "/Count 8") {
		t.Fatalf("the PDF does not have one page per slide: %v", regexp.MustCompile(`/Count \d+`).FindAllString(pdf, -1))
	}
	boxes := regexp.MustCompile(`/MediaBox \[0 0 (\d+) (\d+)\]`).FindAllStringSubmatch(pdf, -1)
	if len(boxes) == 0 || boxes[0][1] != "960" || boxes[0][2] != "540" {
		t.Fatalf("the PDF pages are not 16:9 slides: %v", boxes)
	}
	harness.Quit(t, tm)
}
