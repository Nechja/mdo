package safeurl

import "testing"

func TestLinksKeepOnlyWebMailAndLocalTargets(t *testing.T) {
	for href, want := range map[string]string{
		"https://example.org/a":   "https://example.org/a",
		"http://example.org":      "http://example.org",
		"mailto:a@b.c":            "mailto:a@b.c",
		"notes/next.html":         "notes/next.html",
		"#top":                    "#top",
		"javascript:alert(1)":     "#",
		"\x01javascript:alert(1)": "#",
		"java\tscript:alert(1)":   "#",
		" JaVaScRiPt:alert(1)":    "#",
		"vbscript:msgbox":         "#",
		"data:text/html,<script>": "#",
		"file:///etc/passwd":      "#",
		"\x01\x02notes":           "#",
		"weird:thing":             "#",
	} {
		if got := Link(href); got != want {
			t.Errorf("Link(%q) = %q, want %q", href, got, want)
		}
	}
}

func TestImagesKeepOnlyWebLocalAndPictureData(t *testing.T) {
	for src, ok := range map[string]bool{
		"pics/a.png":                 true,
		"https://example.org/a.png":  true,
		"data:image/png;base64,AAAA": true,
		"data:image/svg+xml,<svg>":   false,
		"data:text/html,<script>":    false,
		"javascript:alert(1)":        false,
		"\x01javascript:alert(1)":    false,
		"file:///home/me/.ssh/id":    false,
		"":                           false,
	} {
		if _, got := Image(src); got != ok {
			t.Errorf("Image(%q) ok = %v, want %v", src, got, ok)
		}
	}
}
