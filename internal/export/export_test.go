package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
	"ffasessions/internal/watch"
)

func TestWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	data := Data{
		Config: &config.Config{RadiusKm: 140, Include: []string{}, Exclude: []string{}},
		Centres: []watch.Centre{
			{Centre: ffa.Centre{Key: "1", Name: "A", Lat: 45, Lon: 4, HasCoords: true}, DistanceKm: 12.34, Watched: true, Reason: watch.Radius},
			{Centre: ffa.Centre{Key: "2", Name: "B"}},
		},
		Sessions:  []ffa.Session{{CentreKey: "1", Date: "2027-01-01", Time: "09:00", Places: 2}},
		CheckedAt: time.Date(2026, 12, 12, 6, 0, 0, 0, time.UTC),
	}
	first, err := Write(dir, data)
	if err != nil {
		t.Fatal(err)
	}

	var centres []map[string]any
	read(t, filepath.Join(dir, "centres.json"), &centres)
	if centres[0]["distance_km"] != 12.3 || centres[0]["reason"] != "radius" || centres[1]["lat"] != nil {
		t.Errorf("centres %v", centres)
	}
	var meta map[string]any
	read(t, filepath.Join(dir, "meta.json"), &meta)
	if meta["checked_at"] != "2026-12-12T06:00:00Z" || len(meta["without_coordinates"].([]any)) != 1 {
		t.Errorf("meta %v", meta)
	}

	data.CheckedAt = data.CheckedAt.Add(24 * time.Hour)
	if same, _ := Write(dir, data); same != first {
		t.Error("le hash ne doit pas dépendre de l'heure de vérification")
	}
	data.Sessions[0].Places = 1
	if changed, _ := Write(dir, data); changed == first {
		t.Error("le hash doit changer avec les places")
	}
}

func read(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatal(err)
	}
}
