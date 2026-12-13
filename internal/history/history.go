// Package history keeps the remaining seats of every session over time. Only
// changes are stored: a session without a new entry has not moved since.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"ffasessions/internal/atomicfile"
	"ffasessions/internal/ffa"
)

// Gone is recorded when a session leaves the page before its date.
const Gone = -1

// Change is a check index followed by the seats seen at that check.
type Change [2]int

type History struct {
	// Checks holds the time of every successful check, in Unix seconds.
	Checks []int64 `json:"checks"`
	// Sessions maps session keys to their changes, oldest first.
	Sessions map[string][]Change `json:"sessions"`
}

// Load returns nil when the file does not exist.
func Load(path string) (*History, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return Decode(data)
}

func Decode(data []byte) (*History, error) {
	h := &History{}
	if err := json.Unmarshal(data, h); err != nil {
		return nil, fmt.Errorf("historique illisible : %w", err)
	}
	for key, changes := range h.Sessions {
		last := -1
		for _, c := range changes {
			if c[0] <= last || c[0] >= len(h.Checks) {
				return nil, fmt.Errorf("historique incohérent : %s", key)
			}
			last = c[0]
		}
	}
	return h, nil
}

func (h *History) Save(path string) error {
	data, err := json.Marshal(h)
	if err != nil {
		return err
	}
	return atomicfile.Write(path, data)
}

// Record adds a check and returns the number of sessions that changed.
func (h *History) Record(now time.Time, sessions []ffa.Session) int {
	if h.Sessions == nil {
		h.Sessions = map[string][]Change{}
	}
	index := len(h.Checks)
	h.Checks = append(h.Checks, now.Unix())
	changed := 0
	set := func(key string, places int) {
		changes := h.Sessions[key]
		if n := len(changes); n > 0 && changes[n-1][1] == places {
			return
		}
		h.Sessions[key] = append(changes, Change{index, places})
		changed++
	}

	seen := make(map[string]bool, len(sessions))
	for _, s := range sessions {
		seen[s.Key()] = true
		set(s.Key(), s.Places)
	}
	// Sessions of the day may already be off the page, which is not a change.
	today := now.Format(ffa.DateLayout)
	for key := range h.Sessions {
		if parts := strings.Split(key, "|"); !seen[key] && len(parts) == 3 && parts[1] > today {
			set(key, Gone)
		}
	}
	return changed
}
