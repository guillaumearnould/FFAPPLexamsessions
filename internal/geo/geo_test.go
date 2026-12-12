package geo

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

func TestDistanceSharedCases(t *testing.T) {
	data, err := os.ReadFile("../../testdata/haversine.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string
		From [2]float64
		To   [2]float64
		Km   float64
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("aucun cas")
	}
	for _, c := range cases {
		got := Distance(c.From[0], c.From[1], c.To[0], c.To[1])
		if math.Abs(got-c.Km) > 0.001 {
			t.Errorf("%s: %.4f km, attendu %.4f", c.Name, got, c.Km)
		}
	}
}
