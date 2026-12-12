// Package export writes the JSON files read by the page.
package export

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"time"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
	"ffasessions/internal/watch"
)

type Data struct {
	Config       *config.Config
	Centres      []watch.Centre
	Sessions     []ffa.Session
	UnknownNames []string
	Repository   string
	CheckedAt    time.Time
}

type centre struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	City       string       `json:"city"`
	Dept       string       `json:"dept"`
	Lat        *float64     `json:"lat"`
	Lon        *float64     `json:"lon"`
	DistanceKm *float64     `json:"distance_km"`
	Watched    bool         `json:"watched"`
	Reason     watch.Reason `json:"reason"`
}

type session struct {
	Centre string `json:"centre"`
	Date   string `json:"date"`
	Time   string `json:"time"`
	Places int    `json:"places"`
	URL    string `json:"url"`
}

type meta struct {
	CheckedAt     string   `json:"checked_at,omitempty"`
	Repository    string   `json:"repository"`
	WithoutCoords []string `json:"without_coordinates"`
	UnknownNames  []string `json:"unknown_names"`
}

// Write creates the files in dir and returns a hash of their content. The
// check time is left out of the hash, otherwise it would change on every run.
func Write(dir string, d Data) (string, error) {
	centres := make([]centre, 0, len(d.Centres))
	m := meta{Repository: d.Repository, WithoutCoords: []string{}, UnknownNames: []string{}}
	m.UnknownNames = append(m.UnknownNames, d.UnknownNames...)
	for _, c := range d.Centres {
		out := centre{ID: c.Key, Name: c.Name, City: c.City, Dept: c.Dept, Watched: c.Watched, Reason: c.Reason}
		if c.HasCoords {
			km := math.Round(c.DistanceKm*10) / 10
			out.Lat, out.Lon, out.DistanceKm = &c.Lat, &c.Lon, &km
		} else {
			m.WithoutCoords = append(m.WithoutCoords, c.Name)
		}
		centres = append(centres, out)
	}
	sessions := make([]session, 0, len(d.Sessions))
	for _, s := range d.Sessions {
		sessions = append(sessions, session{s.CentreKey, s.Date, s.Time, s.Places, s.URL})
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	stamped := m
	stamped.CheckedAt = d.CheckedAt.Format(time.RFC3339)
	hash := sha256.New()
	for _, f := range []struct {
		name          string
		hashed, value any
	}{
		{"centres.json", centres, centres},
		{"sessions.json", sessions, sessions},
		{"config.json", d.Config, d.Config},
		{"meta.json", m, stamped},
	} {
		if err := json.NewEncoder(hash).Encode(f.hashed); err != nil {
			return "", err
		}
		data, err := json.Marshal(f.value)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), append(data, '\n'), 0o644); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
