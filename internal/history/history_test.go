package history

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"ffasessions/internal/ffa"
)

func session(date string, places int) ffa.Session {
	return ffa.Session{CentreKey: "1", Date: date, Time: "09:00", Places: places}
}

func TestRecordKeepsOnlyChanges(t *testing.T) {
	h := &History{}
	day := time.Date(2027, 1, 1, 6, 0, 0, 0, time.UTC)
	for i, step := range []struct {
		sessions []ffa.Session
		changed  int
	}{
		{[]ffa.Session{session("2027-01-03", 2), session("2027-01-09", 5)}, 2},
		{[]ffa.Session{session("2027-01-03", 2), session("2027-01-09", 4)}, 1},
		// The session of the day is over, the other one left the page.
		{nil, 1},
		{[]ffa.Session{session("2027-01-09", 4)}, 1},
	} {
		if got := h.Record(day.AddDate(0, 0, i), step.sessions); got != step.changed {
			t.Errorf("passage %d : %d changements, attendu %d", i, got, step.changed)
		}
	}
	want := map[string][]Change{
		"1|2027-01-03|09:00": {{0, 2}},
		"1|2027-01-09|09:00": {{0, 5}, {1, 4}, {2, Gone}, {3, 4}},
	}
	if len(h.Checks) != 4 || !reflect.DeepEqual(h.Sessions, want) {
		t.Errorf("historique %+v", h)
	}
}

func TestLoadSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	if h, err := Load(path); h != nil || err != nil {
		t.Fatalf("historique absent : %v, %v", h, err)
	}
	h := &History{}
	h.Record(time.Unix(1800000000, 0), []ffa.Session{session("2027-02-01", 3)})
	if err := h.Save(path); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, h) {
		t.Fatalf("relu %+v, %v", got, err)
	}
	for _, invalid := range []string{"{", `{"checks":[1],"sessions":{"1|2027-02-01|09:00":[[1,2]]}}`} {
		if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("erreur attendue pour %s", invalid)
		}
	}
}
