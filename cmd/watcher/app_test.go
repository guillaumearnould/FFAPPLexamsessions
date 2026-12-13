package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ffasessions/internal/history"
	"ffasessions/internal/state"
)

type harness struct {
	app
	t    *testing.T
	sent []string
	page string
	err  error
	down bool
}

func newHarness(t *testing.T) *harness {
	dir := t.TempDir()
	fixture, err := os.ReadFile("../../testdata/sessions.html")
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, page: string(fixture)}
	h.app = app{
		configPath:  filepath.Join(dir, "config.json"),
		statePath:   filepath.Join(dir, "state.json"),
		historyPath: filepath.Join(dir, "history.json"),
		backupPath:  filepath.Join(dir, "history.bin"),
		outDir:      filepath.Join(dir, "data"),
		outputPath:  filepath.Join(dir, "output"),
		now:         time.Date(2026, 12, 12, 6, 7, 0, 0, time.UTC),
		fetch:       func(context.Context) ([]byte, error) { return []byte(h.page), h.err },
		notify: func(_ context.Context, m string) error {
			if h.down {
				return errors.New("telegram indisponible")
			}
			h.sent = append(h.sent, m)
			return nil
		},
	}
	h.configure(140, "")
	return h
}

func (h *harness) configure(radius int, exclude string) {
	h.t.Helper()
	data := fmt.Sprintf(`{"origin":{"name":"Lyon","lat":45.7578,"lon":4.832},"radius_km":%d,
"include":[],"exclude":[%s],"date_min":null,"date_max":null}`, radius, exclude)
	if err := os.WriteFile(h.configPath, []byte(data), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

// setPlaces changes the first session of a watched centre.
func (h *harness) setPlaces(places string) {
	h.t.Helper()
	const cell = "<td>Aéroclub du Dauphiné</td>"
	before, after, ok := strings.Cut(h.page, cell)
	if !ok {
		h.t.Fatal("centre absent de la fixture")
	}
	after = after[strings.Index(after, "</tr>"):]
	h.page = before + cell + "<td>" + places + "</td><td></td>" + after
}

// step runs once and checks the number of messages sent.
func (h *harness) step(name string, wantErr bool, want int) []string {
	h.t.Helper()
	h.sent = nil
	if err := h.run(context.Background()); (err != nil) != wantErr {
		h.t.Fatalf("%s : erreur %v", name, err)
	}
	if len(h.sent) != want {
		h.t.Fatalf("%s : %d messages, attendu %d : %q", name, len(h.sent), want, h.sent)
	}
	return h.sent
}

func TestOpeningIsNotifiedOnce(t *testing.T) {
	h := newHarness(t)
	h.setPlaces("<b>Complet</b>")
	h.step("initialisation", false, 0)
	h.step("sans changement", false, 0)

	h.setPlaces("2")
	h.down = true
	h.step("envoi impossible", true, 0)
	h.down = false
	m := h.step("ouverture", false, 1)[0]
	for _, want := range []string{"Aéroclub du Dauphiné", "LE VERSOUD", "km)", "2 places", "https://examens.ffa-aero.fr/"} {
		if !strings.Contains(m, want) {
			t.Errorf("%q absent du message :\n%s", want, m)
		}
	}
	h.step("déjà notifiée", false, 0)
}

func TestErrorIsReportedOnTransitions(t *testing.T) {
	h := newHarness(t)
	h.step("initialisation", false, 0)

	h.configure(5000, "")
	if m := h.step("config invalide", true, 1)[0]; !strings.Contains(m, "radius_km") {
		t.Errorf("message %q", m)
	}
	h.step("toujours invalide", true, 0)
	h.configure(140, "")
	h.step("rétablie", false, 1)

	h.page = "<html></html>"
	h.step("structure inattendue", true, 1)
	h.err = errors.New("réseau")
	h.step("autre erreur", true, 0)

	st, err := state.Load(h.statePath)
	if err != nil || !st.Failing || len(st.Sessions) != 455 {
		t.Errorf("l'état connu doit survivre aux erreurs : %v", err)
	}
}

func TestErrorOnFirstRun(t *testing.T) {
	h := newHarness(t)
	valid := h.page
	h.page = ""
	h.step("erreur au premier lancement", true, 1)
	h.page = valid
	h.step("rétablissement sans notification de places", false, 1)
}

func TestWatchedCentresChange(t *testing.T) {
	h := newHarness(t)
	h.step("initialisation", false, 0)
	h.configure(175, `"Aéroclub du Dauphiné"`)
	m := h.step("centres modifiés", false, 1)[0]
	added, removed, ok := strings.Cut(m, "Retirés")
	if !ok || !strings.Contains(added, "Aéroclub Val de Durance") || !strings.Contains(removed, "Aéroclub du Dauphiné") {
		t.Errorf("message :\n%s", m)
	}
	h.step("stable", false, 0)
}

func TestDryRunKeepsState(t *testing.T) {
	h := newHarness(t)
	h.keepState = true
	h.step("simulation", false, 0)
	for _, path := range []string{h.statePath, h.historyPath, h.backupPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s ne doit pas être écrit", filepath.Base(path))
		}
	}
}

func TestOutputs(t *testing.T) {
	h := newHarness(t)
	h.step("initialisation", false, 0)
	h.password = "un mot de passe"
	h.step("sans changement", false, 0)
	got, err := os.ReadFile(h.outputPath)
	if want := "data_changed=true\npublish=false\ndata_changed=false\npublish=true\n"; err != nil || string(got) != want {
		t.Errorf("sortie %q, %v", got, err)
	}
}

func TestHistoryIsRestoredFromBackup(t *testing.T) {
	h := newHarness(t)
	h.setPlaces("<b>Complet</b>")
	h.password = "un mot de passe"
	checks := func() int {
		past, err := history.Load(h.historyPath)
		if err != nil || past == nil || len(past.Sessions) != 455 {
			t.Fatalf("historique %v, %v", past, err)
		}
		return len(past.Checks)
	}
	lose := func() {
		if err := os.Remove(h.historyPath); err != nil {
			t.Fatal(err)
		}
	}
	h.step("initialisation", false, 0)
	h.down = true
	h.setPlaces("2")
	h.step("relevé conservé malgré l'échec d'envoi", true, 0)
	h.down = false
	if n := checks(); n != 2 {
		t.Errorf("%d relevés, attendu 2", n)
	}

	lose()
	h.step("reprise depuis la sauvegarde", false, 1)
	if n := checks(); n != 3 {
		t.Errorf("%d relevés, attendu 3", n)
	}

	lose()
	h.password = "un autre mot de passe"
	if m := h.step("mot de passe changé", false, 1)[0]; !strings.Contains(m, "Historique") {
		t.Errorf("message %q", m)
	}
	if n := checks(); n != 1 {
		t.Errorf("%d relevés, attendu 1", n)
	}
	h.step("alerte unique", false, 0)
}
