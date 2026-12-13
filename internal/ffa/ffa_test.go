package ffa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func parseFixture(t *testing.T) *Page {
	t.Helper()
	f, err := os.Open("../../testdata/sessions.html")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	page, err := Parse(f)
	if err != nil {
		t.Fatal(err)
	}
	return page
}

func TestParseFixture(t *testing.T) {
	page := parseFixture(t)
	if len(page.Centres) != 68 || len(page.Sessions) != 455 || len(page.Warnings) != 0 {
		t.Fatalf("%d centres, %d sessions, avertissements %v", len(page.Centres), len(page.Sessions), page.Warnings)
	}
	full := 0
	for _, s := range page.Sessions {
		if s.Places == 0 {
			full++
		}
	}
	if full != 54 {
		t.Errorf("%d sessions complètes, attendu 54", full)
	}
	want := Session{
		CentreKey: "86", Date: "2026-12-16", Time: "09:00", Places: 3,
		URL: "https://examens.ffa-aero.fr/inscription/?id_session=3132",
	}
	if got := page.Sessions[4]; got != want {
		t.Errorf("session %+v, attendu %+v", got, want)
	}
	for _, c := range page.Centres {
		if !c.HasCoords {
			t.Errorf("%s sans coordonnées", c.Name)
		}
	}
}

func row(id, centre, places string) string {
	return `<tr idCentre=` + id + `><td>16/12/2026</td><td>09:00</td><td>FR-X</td><td>69</td><td>` +
		centre + `</td><td>` + places + `</td><td></td></tr>`
}

func document(rows string) string {
	return `<table><thead><tr><th>Date</th><th>Heure</th><th>Région</th><th>Département</th><th>Centre</th>
<th>Nb. places restantes</th><th></th></tr></thead><tbody>` + rows + `</tbody></table>
<jSonCoordinates>[
 {"id":1,"centre":"Aéroclub  d'Été","Ville":"BRON","dept":"69","latitude":"45.7","longitude":"4.9"},
 {"id":2,"centre":"Sans position","Ville":"","dept":"01","latitude":"","longitude":""}
]</jSonCoordinates>`
}

func TestParseMatching(t *testing.T) {
	page, err := Parse(strings.NewReader(document(
		row("1", "Ancien nom", "2") +
			row(`""`, "AÉROCLUB d’été", "Complet") +
			row("2", "Sans position", "1") +
			row("77", "Centre inconnu", "4"))))
	if err != nil {
		t.Fatal(err)
	}
	// Rows 1 and 2 are the same centre, date and time: they are merged.
	if len(page.Sessions) != 3 {
		t.Fatalf("%d sessions : %+v", len(page.Sessions), page.Sessions)
	}
	if s := page.Sessions[0]; s.CentreKey != "1" || s.Places != 2 || s.URL != PageURL {
		t.Errorf("session %+v", s)
	}
	if len(page.Centres) != 3 {
		t.Fatalf("centres %+v", page.Centres)
	}
	for _, c := range page.Centres[1:] {
		if c.HasCoords {
			t.Errorf("%s ne devrait pas avoir de coordonnées", c.Name)
		}
	}
	if c := page.Centres[2]; c.Key != "77" || c.Name != "Centre inconnu" || c.Dept != "69" {
		t.Errorf("centre ajouté %+v", c)
	}
}

func TestParseRejectsUnexpectedStructure(t *testing.T) {
	valid := document(row("1", "A", "2"))
	cases := map[string]string{
		"page vide":        "",
		"sans JSON":        strings.ReplaceAll(valid, "jSonCoordinates", "div"),
		"JSON invalide":    strings.ReplaceAll(valid, `"id":1,`, `"id":`),
		"aucune ligne":     document(""),
		"colonne renommée": strings.ReplaceAll(valid, "<th>Heure</th>", "<th>Horaire</th>"),
		"places illisibles": document(row("1", "A", "2") +
			row("1", "A", "bientôt")),
	}
	for name, doc := range cases {
		if _, err := Parse(strings.NewReader(doc)); err == nil {
			t.Errorf("%s : erreur attendue", name)
		}
	}
}

func TestNormalize(t *testing.T) {
	want := "aéroclub d'été"
	for _, s := range []string{"Aéroclub d'Été", "  AÉROCLUB  d’Été ", "Aéroclub d'Été"} {
		if got := Normalize(s); got != want {
			t.Errorf("Normalize(%q) = %q", s, got)
		}
	}
}

func TestFetchRetries(t *testing.T) {
	valid := document(row("1", "A", "2"))
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls++; calls {
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 2:
			w.Write([]byte(strings.ReplaceAll(valid, "jSonCoordinates", "div")))
		default:
			w.Write([]byte(valid))
		}
	}))
	defer srv.Close()
	body, err := Fetch(context.Background(), srv.Client(), srv.URL, 0)
	if err != nil || string(body) != valid || calls != 3 {
		t.Fatalf("body %q, err %v, %d appels", body, err, calls)
	}
}

func TestFetchGivesUp(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Write([]byte("<html></html>"))
	}))
	defer srv.Close()
	if _, err := Fetch(context.Background(), srv.Client(), srv.URL, 0); err == nil || calls != attempts {
		t.Fatalf("err %v, %d appels", err, calls)
	}
}
