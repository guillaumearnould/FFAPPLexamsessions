package watch

import (
	"os"
	"slices"
	"testing"

	"ffasessions/internal/config"
	"ffasessions/internal/ffa"
)

func lyon() *config.Config {
	return &config.Config{Origin: config.Origin{Name: "Lyon", Lat: 45.7578, Lon: 4.8320}, RadiusKm: 140}
}

func watchedNames(centres []Centre) []string {
	var names []string
	for _, c := range centres {
		if c.Watched {
			names = append(names, c.Name)
		}
	}
	return names
}

func TestSelectFixture(t *testing.T) {
	f, err := os.Open("../../testdata/sessions.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	page, err := ffa.Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	centres, unknown := Select(lyon(), page.Centres)
	want := []string{
		"CRA01 - AURA - Bâtiment des aéroclubs - Lyon BRON",
		"Aéroclub du Dauphiné",
		"Aéroclub du Pays de Lapalisse",
		"Club Aéronautique d'Annemasse",
		"Aéroclub de Montélimar Porte de Provence",
		"CDA Puy de Dôme / CTAA-63",
	}
	if got := watchedNames(centres); !slices.Equal(got, want) {
		t.Errorf("centres surveillés : %q", got)
	}
	if len(unknown) != 0 {
		t.Errorf("noms inconnus : %q", unknown)
	}
}

func TestSelectManual(t *testing.T) {
	near := ffa.Centre{Key: "1", Name: "Proche", Lat: 45.8, Lon: 4.9, HasCoords: true}
	nearExcluded := ffa.Centre{Key: "2", Name: "Proche exclu", Lat: 45.8, Lon: 4.8, HasCoords: true}
	far := ffa.Centre{Key: "3", Name: "Éloigné", Lat: 48.8, Lon: 2.3, HasCoords: true}
	farIncluded := ffa.Centre{Key: "4", Name: "Éloigné inclus", Lat: 48.8, Lon: 2.4, HasCoords: true}
	nowhere := ffa.Centre{Key: "5", Name: "Sans position"}
	nowhereIncluded := ffa.Centre{Key: "6", Name: "Sans position inclus"}

	cfg := lyon()
	cfg.Include = []string{"éloigné  INCLUS", "Sans position inclus", "Disparu"}
	cfg.Exclude = []string{"proche exclu"}
	centres, unknown := Select(cfg, []ffa.Centre{nowhere, nowhereIncluded, far, farIncluded, nearExcluded, near})

	reasons := map[string]Reason{}
	for _, c := range centres {
		reasons[c.Key] = c.Reason
	}
	want := map[string]Reason{"1": Radius, "2": Exclude, "3": None, "4": Include, "5": None, "6": Include}
	for key, reason := range want {
		if reasons[key] != reason {
			t.Errorf("centre %s : %q, attendu %q", key, reasons[key], reason)
		}
	}
	if got := watchedNames(centres); !slices.Equal(got, []string{"Proche", "Éloigné inclus", "Sans position inclus"}) {
		t.Errorf("surveillés : %q", got)
	}
	if !slices.Equal(unknown, []string{"Disparu"}) {
		t.Errorf("inconnus : %q", unknown)
	}
	if centres[len(centres)-1].HasCoords || centres[len(centres)-2].HasCoords {
		t.Error("les centres sans coordonnées doivent être en fin de liste")
	}
}

func TestOpenings(t *testing.T) {
	centres := []Centre{
		{Centre: ffa.Centre{Key: "1"}, Watched: true},
		{Centre: ffa.Centre{Key: "2"}},
	}
	session := func(centre, date string, places int) ffa.Session {
		return ffa.Session{CentreKey: centre, Date: date, Time: "09:00", Places: places}
	}
	known := map[string]int{
		"1|2027-01-01|09:00": 0,
		"1|2027-01-02|09:00": 5,
		"1|2027-01-03|09:00": 1,
		"2|2027-01-01|09:00": 0,
	}
	limit := "2027-01-31"
	cfg := lyon()
	cfg.DateMax = &limit
	got := Openings(cfg, known, centres, []ffa.Session{
		session("1", "2027-01-01", 1), // full -> available
		session("1", "2027-01-02", 2), // decrease
		session("1", "2027-01-03", 4), // increase, already available
		session("1", "2027-01-04", 3), // new
		session("1", "2027-01-05", 0), // new but full
		session("1", "2027-02-01", 3), // out of range
		session("2", "2027-01-01", 3), // not watched
	})
	var dates []string
	for _, s := range got {
		dates = append(dates, s.CentreKey+" "+s.Date)
	}
	if !slices.Equal(dates, []string{"1 2027-01-01", "1 2027-01-04"}) {
		t.Errorf("ouvertures : %q", dates)
	}
}
