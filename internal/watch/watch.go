// Package watch decides which centres are watched and which sessions deserve
// a notification.
package watch

import (
	"cmp"
	"slices"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
	"ffasessions/internal/geo"
)

type Reason string

const (
	None    Reason = ""
	Radius  Reason = "radius"
	Include Reason = "include"
	Exclude Reason = "exclude"
)

type Centre struct {
	ffa.Centre
	DistanceKm float64 // meaningful only when HasCoords is set
	Watched    bool
	Reason     Reason
}

// Select computes (within radius ∪ include) − exclude. Centres are sorted by
// distance, those without coordinates last. The second value lists configured
// names that match no centre.
func Select(cfg *config.Config, centres []ffa.Centre) ([]Centre, []string) {
	manual := map[string]Reason{}
	for _, name := range cfg.Include {
		manual[ffa.Normalize(name)] = Include
	}
	for _, name := range cfg.Exclude {
		manual[ffa.Normalize(name)] = Exclude
	}

	known := map[string]bool{}
	result := make([]Centre, 0, len(centres))
	for _, c := range centres {
		name := ffa.Normalize(c.Name)
		known[name] = true
		w := Centre{Centre: c, Reason: manual[name]}
		if c.HasCoords {
			w.DistanceKm = geo.Distance(cfg.Origin.Lat, cfg.Origin.Lon, c.Lat, c.Lon)
			if w.Reason == None && w.DistanceKm <= cfg.RadiusKm {
				w.Reason = Radius
			}
		}
		w.Watched = w.Reason == Radius || w.Reason == Include
		result = append(result, w)
	}
	slices.SortStableFunc(result, func(a, b Centre) int {
		if a.HasCoords != b.HasCoords {
			if a.HasCoords {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(a.DistanceKm, b.DistanceKm), cmp.Compare(a.Name, b.Name))
	})

	var unknown []string
	for _, name := range slices.Concat(cfg.Include, cfg.Exclude) {
		if !known[ffa.Normalize(name)] {
			unknown = append(unknown, name)
		}
	}
	return result, unknown
}

// Openings returns the sessions of watched centres that went from full to
// available, or that are new with seats left. known maps session keys to the
// seats seen previously.
func Openings(cfg *config.Config, known map[string]int, centres []Centre, sessions []ffa.Session) []ffa.Session {
	watched := map[string]bool{}
	for _, c := range centres {
		watched[c.Key] = c.Watched
	}
	var open []ffa.Session
	for _, s := range sessions {
		if s.Places > 0 && known[s.Key()] == 0 && watched[s.CentreKey] && cfg.InRange(s.Date) {
			open = append(open, s)
		}
	}
	return open
}
