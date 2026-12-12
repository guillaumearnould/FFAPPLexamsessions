// Package config reads and validates config.json.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"ffasessions/internal/ffa"
)

// Same bounds as the slider on the page.
const (
	MinRadiusKm = 25
	MaxRadiusKm = 600
)

type Origin struct {
	Name string  `json:"name"`
	Lat  float64 `json:"lat"`
	Lon  float64 `json:"lon"`
}

type Config struct {
	Origin   Origin   `json:"origin"`
	RadiusKm float64  `json:"radius_km"`
	Include  []string `json:"include"`
	Exclude  []string `json:"exclude"`
	DateMin  *string  `json:"date_min"`
	DateMax  *string  `json:"date_max"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return Parse(data)
}

func Parse(data []byte) (*Config, error) {
	// Pointers tell a missing field from a zero value.
	var raw struct {
		Origin *struct {
			Name *string  `json:"name"`
			Lat  *float64 `json:"lat"`
			Lon  *float64 `json:"lon"`
		} `json:"origin"`
		RadiusKm *float64  `json:"radius_km"`
		Include  *[]string `json:"include"`
		Exclude  *[]string `json:"exclude"`
		DateMin  *string   `json:"date_min"`
		DateMax  *string   `json:"date_max"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("JSON invalide : %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("JSON invalide : contenu après l'objet")
	}

	switch {
	case raw.Origin == nil || raw.Origin.Name == nil || raw.Origin.Lat == nil || raw.Origin.Lon == nil:
		return nil, errors.New("origin : name, lat et lon sont obligatoires")
	case raw.RadiusKm == nil:
		return nil, errors.New("radius_km est obligatoire")
	case raw.Include == nil || raw.Exclude == nil:
		return nil, errors.New("include et exclude sont obligatoires (listes, éventuellement vides)")
	}
	cfg := &Config{
		Origin:   Origin{Name: *raw.Origin.Name, Lat: *raw.Origin.Lat, Lon: *raw.Origin.Lon},
		RadiusKm: *raw.RadiusKm,
		Include:  *raw.Include,
		Exclude:  *raw.Exclude,
		DateMin:  raw.DateMin,
		DateMax:  raw.DateMax,
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func (c *Config) validate() error {
	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if strings.TrimSpace(c.Origin.Name) == "" {
		fail("origin.name est vide")
	}
	if c.Origin.Lat < -90 || c.Origin.Lat > 90 {
		fail("origin.lat hors limites : %v", c.Origin.Lat)
	}
	if c.Origin.Lon < -180 || c.Origin.Lon > 180 {
		fail("origin.lon hors limites : %v", c.Origin.Lon)
	}
	if c.RadiusKm < MinRadiusKm || c.RadiusKm > MaxRadiusKm {
		fail("radius_km doit être entre %d et %d : %v", MinRadiusKm, MaxRadiusKm, c.RadiusKm)
	}

	included := map[string]bool{}
	for _, name := range c.Include {
		if ffa.Normalize(name) == "" {
			fail("include contient un nom vide")
		}
		included[ffa.Normalize(name)] = true
	}
	for _, name := range c.Exclude {
		key := ffa.Normalize(name)
		if key == "" {
			fail("exclude contient un nom vide")
		} else if included[key] {
			fail("%q est à la fois dans include et exclude", name)
		}
	}

	datesOK := true
	for _, d := range []struct {
		field string
		value *string
	}{{"date_min", c.DateMin}, {"date_max", c.DateMax}} {
		if d.value == nil {
			continue
		}
		if _, err := time.Parse(ffa.DateLayout, *d.value); err != nil {
			fail("%s doit être au format AAAA-MM-JJ : %q", d.field, *d.value)
			datesOK = false
		}
	}
	if datesOK && c.DateMin != nil && c.DateMax != nil && *c.DateMin > *c.DateMax {
		fail("date_min est après date_max")
	}
	return errors.Join(errs...)
}

// InRange reports whether an ISO date is within the configured bounds.
func (c *Config) InRange(date string) bool {
	return (c.DateMin == nil || date >= *c.DateMin) && (c.DateMax == nil || date <= *c.DateMax)
}
