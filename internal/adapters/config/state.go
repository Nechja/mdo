package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/ports"
)

const sessionVersion = 1

func (s *Store) LoadSession() (settings.Session, []ports.ConfigWarning) {
	path := s.paths.SessionFile()
	out := settings.Session{Version: sessionVersion}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, []ports.ConfigWarning{{File: path, Message: err.Error()}}
	}
	if _, err := toml.Decode(string(data), &out); err != nil {
		return settings.Session{Version: sessionVersion}, []ports.ConfigWarning{parseWarning(path, err)}
	}
	out.Version = sessionVersion
	for i := range out.Vaults {
		v := &out.Vaults[i]
		v.ActiveTab = max(0, min(v.ActiveTab, len(v.Tabs)-1))
	}
	return out, nil
}

func (s *Store) UpdateSession(change func(disk settings.Session) settings.Session) error {
	if err := os.MkdirAll(filepath.Dir(s.paths.SessionFile()), 0o700); err != nil {
		return err
	}
	unlock, err := lockFile(s.paths.SessionFile() + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	disk, warnings := s.LoadSession()
	if len(warnings) > 0 {
		if err := s.keepCorruptSession(); err != nil {
			return &fs.PathError{Op: "update", Path: s.paths.SessionFile(), Err: fmt.Errorf("%w (no copy saved: %v)", ErrSessionLeftAlone, err)}
		}
		return &fs.PathError{Op: "update", Path: s.paths.SessionFile(), Err: ErrUnreadableSession}
	}
	return s.SaveSession(change(disk))
}

var lockPatience = time.Second

var (
	ErrLocked            = errors.New("another mdo is holding the session file")
	ErrUnreadableSession = errors.New("the session file could not be read, so it was left alone (a copy is in session.toml.bak)")
	ErrSessionLeftAlone  = errors.New("the session file could not be read, so it was left alone")
)

func (s *Store) keepCorruptSession() error {
	path := s.paths.SessionFile()
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if old, err := os.ReadFile(path + ".bak"); err == nil && bytes.Equal(old, data) {
		return nil
	}
	return writeAtomic(path+".bak", data, 0o600)
}

func (s *Store) SaveSession(sess settings.Session) error {
	sess.Version = sessionVersion
	var buf bytes.Buffer
	buf.WriteString("# mdo session state. Written by mdo; not meant for editing.\n")
	if err := toml.NewEncoder(&buf).Encode(sess); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeAtomic(s.paths.SessionFile(), buf.Bytes(), 0o600)
}

func (s *Store) LoadDictionary() ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.readDictionary()
}

func (s *Store) readDictionary() ([]string, error) {
	data, err := os.ReadFile(s.paths.DictionaryFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var words []string
	seen := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		w := strings.TrimSpace(line)
		if w == "" || strings.HasPrefix(w, "#") || seen[w] {
			continue
		}
		seen[w] = true
		words = append(words, w)
	}
	return words, nil
}

func (s *Store) AddDictionaryWord(word string) error {
	word = strings.TrimSpace(word)
	if word == "" || strings.ContainsAny(word, "\n\r") || strings.HasPrefix(word, "#") {
		return errors.New("not a dictionary word: " + strings.TrimSpace(word))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	words, err := s.readDictionary()
	if err != nil {
		return err
	}
	for _, w := range words {
		if w == word {
			return nil
		}
	}

	data, err := os.ReadFile(s.paths.DictionaryFile())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return unwritable(s.paths.DictionaryFile(), writeAtomic(s.paths.DictionaryFile(), []byte(text+word+"\n"), 0o644))
}

func (s *Store) RemoveDictionaryWord(word string) error {
	word = strings.TrimSpace(word)
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(s.paths.DictionaryFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	kept := lines[:0]
	removed := false
	for _, line := range lines {
		if strings.TrimSpace(line) == word && word != "" {
			removed = true
			continue
		}
		kept = append(kept, line)
	}
	if !removed {
		return nil
	}
	return unwritable(s.paths.DictionaryFile(), writeAtomic(s.paths.DictionaryFile(), []byte(strings.Join(kept, "\n")), 0o644))
}
