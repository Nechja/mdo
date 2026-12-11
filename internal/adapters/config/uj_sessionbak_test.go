package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/settings"
)

func TestUJACorruptSessionNeverClaimsABackupItCouldNotWrite(t *testing.T) {
	s := newStore(t)
	path := s.paths.SessionFile()
	if err := os.MkdirAll(filepath.Join(path+".bak", "occupied"), 0o700); err != nil {
		t.Fatal(err)
	}
	corrupt := "[[vaults]]\nroot = \"/Ünïcode\"\ntabs = [ broken\n"
	if err := os.WriteFile(path, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.UpdateSession(func(disk settings.Session) settings.Session { return disk })
	if errors.Is(err, ErrUnreadableSession) || !errors.Is(err, ErrSessionLeftAlone) || strings.Contains(err.Error(), "a copy is in") {
		t.Fatalf("UpdateSession = %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != corrupt {
		t.Fatalf("the corrupt session was touched: %q", got)
	}
}
