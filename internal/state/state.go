// Package state persists what the previous run saw.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"ffasessions/internal/ffa"
	"ffasessions/internal/watch"
)

type State struct {
	// Sessions maps session keys to remaining seats. Nil until a first run
	// succeeds.
	Sessions map[string]int `json:"sessions"`
	// Watched maps centre keys to names.
	Watched map[string]string `json:"watched"`
	// Failing is set once an error has been reported, until things recover.
	Failing  bool   `json:"failing"`
	DataHash string `json:"data_hash"`
}

func (s *State) Initialized() bool { return s.Sessions != nil }

// Load returns an empty state when the file does not exist.
func Load(path string) (*State, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &State{}, nil
	}
	if err != nil {
		return nil, err
	}
	s := &State{}
	if err := json.Unmarshal(data, s); err != nil {
		return nil, fmt.Errorf("état illisible : %w", err)
	}
	return s, nil
}

func (s *State) Save(path string) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// Update records the current sessions. Sessions missing from the page are kept
// until their date has passed, so that a temporary disappearance does not make
// them look new.
func (s *State) Update(sessions []ffa.Session, today string) {
	next := make(map[string]int, len(sessions))
	for key, places := range s.Sessions {
		if parts := strings.Split(key, "|"); len(parts) == 3 && parts[1] >= today {
			next[key] = places
		}
	}
	for _, session := range sessions {
		next[session.Key()] = session.Places
	}
	s.Sessions = next
}

// SetWatched replaces the watched centres and returns the keys added and the
// names removed. Nothing is reported on the first run.
func (s *State) SetWatched(centres []watch.Centre) (added map[string]bool, removed []string) {
	first := s.Watched == nil
	next := map[string]string{}
	added = map[string]bool{}
	for _, c := range centres {
		if !c.Watched {
			continue
		}
		next[c.Key] = c.Name
		if _, ok := s.Watched[c.Key]; !ok && !first {
			added[c.Key] = true
		}
	}
	for key, name := range s.Watched {
		if _, ok := next[key]; !ok {
			removed = append(removed, name)
		}
	}
	s.Watched = next
	return added, removed
}
