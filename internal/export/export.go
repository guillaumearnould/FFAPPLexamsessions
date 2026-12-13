// Package export writes the encrypted file read by the page.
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
	"ffasessions/internal/history"
	"ffasessions/internal/vault"
	"ffasessions/internal/watch"
)

// FileName is the encrypted file created in the output directory.
const FileName = "data.bin"

type Data struct {
	Config       *config.Config
	Centres      []watch.Centre
	Sessions     []ffa.Session
	History      *history.History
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

type payload struct {
	Config   *config.Config   `json:"config"`
	Centres  []centre         `json:"centres"`
	Sessions []session        `json:"sessions"`
	Meta     meta             `json:"meta"`
	History  *history.History `json:"history"`
}

// Write creates the file in dir and returns a hash of its content. The check
// times are left out of the hash, otherwise it would change on every run.
// Nothing is written without a password.
func Write(dir string, password vault.Password, d Data) (string, error) {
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

	p := payload{d.Config, centres, sessions, m, &history.History{Sessions: d.History.Sessions}}
	hashed, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(hashed)
	hash := hex.EncodeToString(sum[:])
	if password == "" {
		return hash, nil
	}

	p.Meta.CheckedAt = d.CheckedAt.Format(time.RFC3339)
	p.History = d.History
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	sealed, err := password.Seal(data)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return hash, os.WriteFile(filepath.Join(dir, FileName), sealed, 0o644)
}
