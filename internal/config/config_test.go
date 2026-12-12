package config

import (
	"strings"
	"testing"
)

const valid = `{
  "origin": {"name": "Lyon", "lat": 45.7578, "lon": 4.8320},
  "radius_km": 140,
  "include": ["Aéroclub A"],
  "exclude": ["Aéroclub B"],
  "date_min": null, "date_max": "2027-03-01"
}`

func TestRepositoryConfigIsValid(t *testing.T) {
	if _, err := Load("../../config.json"); err != nil {
		t.Fatal(err)
	}
}

func TestParse(t *testing.T) {
	cfg, err := Parse([]byte(valid))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Origin.Name != "Lyon" || cfg.RadiusKm != 140 || cfg.DateMin != nil || *cfg.DateMax != "2027-03-01" {
		t.Errorf("config %+v", cfg)
	}
	if !cfg.InRange("2027-03-01") || cfg.InRange("2027-03-02") {
		t.Error("bornes de dates incorrectes")
	}
}

func TestParseInvalid(t *testing.T) {
	cases := map[string][2]string{
		"champ inconnu":        {`"radius_km": 140`, `"radius_km": 140, "rayon": 3`},
		"champ manquant":       {`"radius_km": 140,`, ``},
		"include manquant":     {`"include": ["Aéroclub A"],`, ``},
		"latitude manquante":   {`"lat": 45.7578, `, ``},
		"latitude hors limite": {`45.7578`, `95`},
		"rayon trop petit":     {`140`, `10`},
		"rayon trop grand":     {`140`, `601`},
		"rayon en texte":       {`140`, `"140"`},
		"nom vide":             {`"Aéroclub A"`, `" "`},
		"conflit":              {`"Aéroclub B"`, `"AÉROCLUB  a"`},
		"date invalide":        {`"2027-03-01"`, `"01/03/2027"`},
		"date impossible":      {`"2027-03-01"`, `"2027-02-30"`},
		"dates inversées":      {`"date_min": null`, `"date_min": "2027-04-01"`},
		"contenu superflu":     {`"2027-03-01"` + "\n}", `null} {}`},
	}
	for name, c := range cases {
		data := strings.Replace(valid, c[0], c[1], 1)
		if data == valid {
			t.Fatalf("%s : remplacement sans effet", name)
		}
		if _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
	}
}
