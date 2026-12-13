package export

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
	"ffasessions/internal/history"
	"ffasessions/internal/vault"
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
		History:   &history.History{},
		CheckedAt: time.Date(2026, 12, 12, 6, 0, 0, 0, time.UTC),
	}
	data.History.Record(data.CheckedAt, data.Sessions)
	password, err := vault.NewPassword("un mot de passe")
	if err != nil {
		t.Fatal(err)
	}
	first, err := Write(dir, password, data)
	if err != nil {
		t.Fatal(err)
	}

	sealed, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := password.Open(sealed)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Centres, Sessions []map[string]any
		Meta              map[string]any
		History           history.History
	}
	if err := json.Unmarshal(plain, &got); err != nil {
		t.Fatal(err)
	}
	if got.Centres[0]["distance_km"] != 12.3 || got.Centres[0]["reason"] != "radius" || got.Centres[1]["lat"] != nil {
		t.Errorf("centres %v", got.Centres)
	}
	if got.Meta["checked_at"] != "2026-12-12T06:00:00Z" || len(got.Meta["without_coordinates"].([]any)) != 1 {
		t.Errorf("meta %v", got.Meta)
	}
	if len(got.Sessions) != 1 || len(got.History.Checks) != 1 || len(got.History.Sessions) != 1 {
		t.Errorf("sessions %v, historique %+v", got.Sessions, got.History)
	}

	data.CheckedAt = data.CheckedAt.Add(24 * time.Hour)
	data.History.Record(data.CheckedAt, data.Sessions)
	if same, _ := Write(dir, password, data); same != first {
		t.Error("le hash ne doit pas dépendre de l'heure de vérification")
	}
	data.Sessions[0].Places = 1
	if changed, _ := Write(dir, password, data); changed == first {
		t.Error("le hash doit changer avec les places")
	}
}

func TestWriteWithoutPassword(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	hash, err := Write(dir, "", Data{Config: &config.Config{}, History: &history.History{}})
	if err != nil || hash == "" {
		t.Fatalf("hash %q, %v", hash, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("rien ne doit être écrit sans mot de passe")
	}
}
