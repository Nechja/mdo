package studio

import (
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJBackupOptionsLiveOnTheVaultPage(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Rows: 60})
	prefsPage(tm, "Vault & Notes", "Keep earlier versions of my notes")
	tm.WaitFor("Also copy them to the remote")
	tm.WaitFor("Backed-up folders")
	if tm.Screen().Contains("Git: Keep earlier") {
		t.Fatalf("backup options still carry the plugin prefix:\n%s", tm.Screen().Text())
	}
}
