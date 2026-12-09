package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/internal/core/settings"
)

func TestACorruptSessionFileIsKeptNotOverwritten(t *testing.T) {
	s := newStore(t)
	path := s.paths.SessionFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	corrupt := "[[vaults]]\nroot = \"/other\"\ntabs = [ this is not toml\n"
	if err := os.WriteFile(path, []byte(corrupt), 0o600); err != nil {
		t.Fatal(err)
	}
	err := s.UpdateSession(func(disk settings.Session) settings.Session {
		disk.Vaults = append(disk.Vaults, settings.VaultSession{Root: "/mine"})
		return disk
	})
	if !errors.Is(err, ErrUnreadableSession) {
		t.Fatalf("UpdateSession on a corrupt file = %v", err)
	}
	for _, p := range []string{path, path + ".bak"} {
		if got, _ := os.ReadFile(p); string(got) != corrupt {
			t.Fatalf("%s = %q, want the corrupt session kept", filepath.Base(p), got)
		}
	}
}

func TestASessionUpdateGivesUpWhenAnotherInstanceHoldsTheLock(t *testing.T) {
	s := newStore(t)
	if err := os.MkdirAll(filepath.Dir(s.paths.SessionFile()), 0o700); err != nil {
		t.Fatal(err)
	}
	unlock, err := lockFile(s.paths.SessionFile() + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	saved := lockPatience
	lockPatience = 100 * time.Millisecond
	defer func() { lockPatience = saved }()
	start := time.Now()
	err = s.UpdateSession(func(disk settings.Session) settings.Session { return disk })
	if !errors.Is(err, ErrLocked) || time.Since(start) > 2*time.Second {
		t.Fatalf("UpdateSession under a held lock = %v after %v", err, time.Since(start))
	}
}
