package spell

import (
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
	corespell "mdoffice/internal/core/spell"
)

func technicalFlags(t *testing.T, lines ...string) []string {
	t.Helper()
	c, err := corespell.New(corespell.EnUS)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Wait(); err != nil {
		t.Fatal(err)
	}
	st := &docState{pending: map[int]bool{}}
	result := st.sweepLines(lines, markdown.LanguageMarkdown, nil, c.Revision(), c)
	var out []string
	for _, issues := range result.issues {
		for _, m := range issues {
			out = append(out, m.Word)
		}
	}
	return out
}

func TestUJSpellSkipsTechnicalTokensInProse(t *testing.T) {
	lines := []string{
		"# Restarting the web server",
		"",
		"Run `systemctl restart nginxd` then check /etc/nginx/sites-enabled and ~/.config/mdo too.",
		"The getUserById helper reads MAX_RETRIES and node_modules from src/components and lib/utils/helpers.",
		"Prose like and/or or input/output still reads, so a wrold beside it is flagged.",
		"Ports 8080 and x86_64 builds, sha256sum, k8s, v1.2.3 and HTTPS or SSHD work.",
		"Edit C:\\Users\\admin\\notes.txt or ./scripts/deploy.sh or config.yaml.",
		"```bash",
		"sudo apt-get install -y fooqux barbazz",
		"```",
		"    indented codeblok wordd",
		"A real mistaek stays flagged.",
	}
	got := technicalFlags(t, lines...)
	if strings.Join(got, ",") != "wrold,mistaek" {
		t.Fatalf("flagged %q, want only the real misspelling", got)
	}
}
