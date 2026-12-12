package state

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"ffasessions/internal/ffa"
	"ffasessions/internal/watch"
)

func TestLoadSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s, err := Load(path)
	if err != nil || s.Initialized() {
		t.Fatalf("état absent : %+v, %v", s, err)
	}
	s.Update(nil, "2027-01-01")
	s.SetWatched(nil)
	s.Failing, s.DataHash = true, "abc"
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil || !got.Initialized() || !reflect.DeepEqual(got, s) {
		t.Fatalf("relu %+v, %v", got, err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Error("erreur attendue sur un état corrompu")
	}
}

func TestUpdateKeepsMissingSessionsUntilTheirDate(t *testing.T) {
	s := &State{Sessions: map[string]int{
		"1|2026-12-31|09:00": 2,
		"1|2027-01-01|09:00": 3,
		"1|2027-01-02|09:00": 4,
	}}
	s.Update([]ffa.Session{{CentreKey: "1", Date: "2027-01-02", Time: "09:00", Places: 0}}, "2027-01-01")
	want := map[string]int{"1|2027-01-01|09:00": 3, "1|2027-01-02|09:00": 0}
	if !maps.Equal(s.Sessions, want) {
		t.Errorf("sessions %v", s.Sessions)
	}
}

func TestSetWatched(t *testing.T) {
	centre := func(key, name string) watch.Centre {
		return watch.Centre{Centre: ffa.Centre{Key: key, Name: name}, Watched: true}
	}
	s := &State{}
	if added, removed := s.SetWatched([]watch.Centre{centre("1", "A"), centre("2", "B")}); len(added)+len(removed) != 0 {
		t.Errorf("premier lancement : %v, %v", added, removed)
	}
	added, removed := s.SetWatched([]watch.Centre{centre("2", "B"), centre("3", "C"), {Centre: ffa.Centre{Key: "4"}}})
	if !maps.Equal(added, map[string]bool{"3": true}) || !slices.Equal(removed, []string{"A"}) {
		t.Errorf("ajoutés %v, retirés %v", added, removed)
	}
}
